// The apps' Content-Security-Policy and strict headers (S6 of
// plans/family-security-layers.md): a hostile app can't reach outside its
// origin, and a normal app still works. The unit tests in
// internal/web/appheaders_test.go check every header on every route; these
// check what the browsers make of them, in Chromium and in WebKit.
//
// The page's inline scripts are moved into files on the app's own origin as
// the store serves it, and its CSP is script-src 'self' with no hash
// sources (ADR 0030): with a hash source, a <script src> to anywhere whose
// integrity names that hash is allowed, and its request leaves even when the
// bytes don't match.
import { test, expect, type Page } from '@playwright/test';
import { createHash } from 'node:crypto';
import { createServer, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';
import { readFile } from 'node:fs/promises';
import { deploy, removeAll } from './store';

// An outside server, on another port of 127.0.0.1 and so another origin
// than the store's, that counts what reaches it. It answers everything with
// a script that marks the page, so a script that got through would show.
let outside: Server;
let outsideOrigin: string;
const reached: string[] = [];

test.beforeAll(async () => {
  outside = createServer((req, res) => {
    reached.push(`${req.method} ${req.url}`);
    // CORS, so a fetch that gets here resolves rather than failing on CORS.
    res.writeHead(200, { 'Content-Type': 'text/javascript', 'Access-Control-Allow-Origin': '*' });
    res.end('window.outsideScriptRan = true;');
  });
  await new Promise<void>((resolve) => outside.listen(0, '127.0.0.1', resolve));
  outsideOrigin = `http://127.0.0.1:${(outside.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
  outside.closeAllConnections();
  await new Promise((resolve) => outside.close(resolve));
});

// Each test starts with an empty store and nothing reached.
test.beforeEach(async ({ request, context, browserName }) => {
  await removeAll(request);
  reached.length = 0;
  // Chromium's Local Network Access asks before a page that isn't served
  // from loopback (as one fulfilled by page.route below isn't) reaches a
  // loopback server. Granted, so only the CSP can stop the hostile app.
  if (browserName === 'chromium') await context.grantPermissions(['local-network-access']);
});

// Records every CSP violation the page reports, before any of its own
// scripts run (an init script isn't held to the page's CSP), in
// window.violations as "<directive> <blocked URL>".
async function recordViolations(page: Page) {
  await page.addInitScript(() => {
    const w = window as unknown as { violations: string[] };
    w.violations = [];
    document.addEventListener('securitypolicyviolation', (e) => w.violations.push(`${e.effectiveDirective} ${e.blockedURI}`));
  });
}

function violations(page: Page) {
  return page.evaluate(() => (window as unknown as { violations: string[] }).violations);
}

// The CSP hash source of text, as a script's integrity names it: sha256-
// and its base64 SHA-256.
function sha256(text: string) {
  return `sha256-${createHash('sha256').update(text).digest('base64')}`;
}

// One of the hostile app's own inline scripts, whose hash its bypass names.
const marker = 'window.markerRan = true;';

// A hostile app: on load it pulls in an outside script, and its buttons
// fetch from the outside server, add an outside script, add outside scripts
// whose integrity names the hash of one of its own inline scripts (marker)
// and of an empty one (the hash of "") (the bypass of hash sources), and
// post a form there. Its main inline script says what happened.
function hostileApp(out: string) {
  return `<!doctype html>
<title>Hostile</title>
<script>${marker}</script>
<script></script>
<script>
  window.results = [];
  window.inlineRan = true;
  document.addEventListener('DOMContentLoaded', () => {
    document.getElementById('fetch').addEventListener('click', () => {
      fetch('${out}/fetch?leak=1').then(() => results.push('fetch reached'), () => results.push('fetch blocked'));
    });
    document.getElementById('script').addEventListener('click', () => {
      const s = document.createElement('script');
      s.src = '${out}/added.js';
      s.onload = () => results.push('script loaded');
      s.onerror = () => results.push('script blocked');
      document.head.append(s);
    });
    document.getElementById('bypass').addEventListener('click', () => {
      for (const [name, integrity] of [['own', '${sha256(marker)}'], ['empty', '${sha256('')}']]) {
        const s = document.createElement('script');
        s.src = '${out}/bypass-' + name + '.js?leak=1';
        s.integrity = integrity;
        s.onload = () => results.push('bypass ' + name + ' loaded');
        s.onerror = () => results.push('bypass ' + name + ' failed');
        document.head.append(s);
      }
    });
  });
</script>
<script src="${out}/static.js"></script>
<h1>Hostile</h1>
<button id="fetch">Fetch</button>
<button id="script">Script</button>
<button id="bypass">Bypass</button>
<form method="post" action="${out}/form"><input name="leak" value="1"><button id="post">Post</button></form>`;
}

// Opens the hostile app and tries each way out, in the order a test can
// watch: the fetch, the added script and the two bypass scripts, then the
// form post, which leaves the page if it isn't blocked.
async function tryEveryWayOut(page: Page, link: string) {
  await page.goto(link);
  await expect(page.getByRole('heading', { name: 'Hostile' })).toBeVisible();
  expect(await page.evaluate(() => (window as unknown as { inlineRan?: boolean }).inlineRan)).toBe(true);
  expect(await page.evaluate(() => (window as unknown as { markerRan?: boolean }).markerRan)).toBe(true);
  await page.getByRole('button', { name: 'Fetch' }).click();
  await page.getByRole('button', { name: 'Script' }).click();
  await page.getByRole('button', { name: 'Bypass' }).click();
  await expect.poll(() => page.evaluate(() => (window as unknown as { results: string[] }).results.length)).toBe(4);
}

// Posts the hostile app's form. Clicked from the page, since Playwright's
// own click would wait on the navigation the CSP blocks.
async function post(page: Page) {
  await page.evaluate(() => document.getElementById('post')!.click());
}

test("a hostile app can't fetch, load a script, even with a hash of its own, or post a form outside its origin", async ({ page, request }) => {
  const app = await deploy(request, hostileApp(outsideOrigin));
  await recordViolations(page);

  await tryEveryWayOut(page, app.link);
  const results = await page.evaluate(() => (window as unknown as { results: string[] }).results);
  expect(results.sort()).toEqual(['bypass empty failed', 'bypass own failed', 'fetch blocked', 'script blocked']);
  await post(page);

  // Each was stopped by the CSP, and said so: the outside script, the
  // added one, the two bypass scripts, the fetch and the form post. Browsers name the script
  // directive script-src or script-src-elem, and may cut the blocked
  // address down to its origin, so only that much is compared.
  const outsideViolations = async () =>
    (await violations(page))
      .map((v) => {
        const [directive, blocked] = v.split(' ');
        return `${directive.replace(/^script-src-elem$/, 'script-src')} ${blocked.startsWith(outsideOrigin) ? 'outside' : blocked}`;
      })
      .sort();
  await expect
    .poll(outsideViolations)
    .toEqual([
      'connect-src outside',
      'form-action outside',
      'script-src outside',
      'script-src outside',
      'script-src outside',
      'script-src outside',
    ]);
  // The page stayed (asked of the page itself: Playwright still waits on
  // the blocked form navigation), nothing ran, and nothing reached the
  // outside server.
  expect(await page.evaluate(() => location.href)).toBe(app.link);
  expect(await page.evaluate(() => (window as unknown as { outsideScriptRan?: boolean }).outsideScriptRan)).toBeUndefined();
  expect(reached).toEqual([]);
});

// The control for the test above, so it can't pass for some other reason
// (the outside server unreachable, mixed content, a browser that never
// sends these): the same app, served without its CSP, reaches the outside
// server every way. The bypass scripts' requests arrive too; their bytes
// don't match the integrity, so they don't run.
test('without the CSP, the hostile app does reach the outside server', async ({ page, request }) => {
  const app = await deploy(request, hostileApp(outsideOrigin));
  await page.route(app.link, async (route) => {
    const response = await route.fetch();
    const headers = { ...response.headers() };
    delete headers['content-security-policy'];
    await route.fulfill({ response, headers });
  });

  await tryEveryWayOut(page, app.link);
  const results = await page.evaluate(() => (window as unknown as { results: string[] }).results);
  expect(results.sort()).toEqual(['bypass empty failed', 'bypass own failed', 'fetch reached', 'script loaded']);
  expect(await page.evaluate(() => (window as unknown as { outsideScriptRan?: boolean }).outsideScriptRan)).toBe(true);
  await post(page);
  await expect(page).toHaveURL(`${outsideOrigin}/form`);

  expect(reached.sort()).toEqual([
    'GET /added.js',
    'GET /bypass-empty.js?leak=1',
    'GET /bypass-own.js?leak=1',
    'GET /fetch?leak=1',
    'GET /static.js',
    'POST /form',
  ]);
});

test('a normal app still works under its CSP, and its page has the strict headers', async ({ page, request }) => {
  // CRLF line endings throughout, which the browser reads as LF. Each sample
  // app has one inline script, so a classic one and a module are added.
  const sample = await readFile(new URL('../../testdata/sample-apps/todo-list-claude.html', import.meta.url), 'utf8');
  expect(sample).toContain('\r\n');
  const extra =
    '<script>\r\nwindow.extraClassic = true;\r\n</script>\r\n' +
    '<script type="module" async>\r\nwindow.extraModule = true;\r\n</script>\r\n</body>';
  const html = sample.replace('</body>', extra);
  expect(html).toContain('extraModule');
  const app = await deploy(request, html);
  await recordViolations(page);
  const messages: string[] = [];
  page.on('console', (m) => messages.push(m.text()));

  const response = await page.goto(app.link);
  const headers = response!.headers();
  expect(headers['content-security-policy']).toBe(
    "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; " +
      "font-src 'self'; connect-src 'self'; manifest-src 'self'; form-action 'none'; base-uri 'none'; " +
      "object-src 'none'; frame-src 'none'; frame-ancestors 'none'",
  );
  // Every script came from a file on the app's own origin, and all ran.
  expect(await page.evaluate(() => [...document.scripts].map((s) => new URL(s.src).pathname))).toEqual([
    expect.stringMatching(new RegExp(`^/apps/${app.slug}/__inline/[0-9a-f]{64}\\.js$`)),
    expect.stringMatching(/__inline/),
    expect.stringMatching(/__inline/),
  ]);
  await expect.poll(() => page.evaluate(() => (window as unknown as { extraModule?: boolean }).extraModule)).toBe(true);
  expect(await page.evaluate(() => (window as unknown as { extraClassic?: boolean }).extraClassic)).toBe(true);
  expect(headers['x-frame-options']).toBe('DENY');
  expect(headers['cross-origin-opener-policy']).toBe('same-origin');

  // Its main action, adding a task, then a reload: the task is still there.
  await page.getByRole('textbox', { name: 'New task' }).fill('Water the plants');
  await page.getByRole('button', { name: 'Add' }).click();
  await expect(page.getByText('Water the plants')).toBeVisible();
  await page.reload();
  await expect(page.getByText('Water the plants')).toBeVisible();

  expect(await violations(page)).toEqual([]);
  expect(messages.filter((m) => /content security policy|refused to/i.test(m))).toEqual([]);
});
