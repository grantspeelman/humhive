// The apps' Content-Security-Policy and strict headers (S6 of
// plans/family-security-layers.md): a hostile app can't reach outside its
// origin, and a normal app still works. The unit tests in
// internal/web/appheaders_test.go check every header on every route; these
// check what the browsers make of them, in Chromium and in WebKit.
import { test, expect, type Page } from '@playwright/test';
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

// A hostile app: on load it pulls in an outside script, and its buttons
// fetch from the outside server, add an outside script and post a form
// there. Its one inline script (allowed by its hash) says what happened.
function hostileApp(out: string) {
  return `<!doctype html>
<title>Hostile</title>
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
  });
</script>
<script src="${out}/static.js"></script>
<h1>Hostile</h1>
<button id="fetch">Fetch</button>
<button id="script">Script</button>
<form method="post" action="${out}/form"><input name="leak" value="1"><button id="post">Post</button></form>`;
}

// Opens the hostile app and tries each way out, in the order a test can
// watch: the fetch and the added script, then the form post, which leaves
// the page if it isn't blocked.
async function tryEveryWayOut(page: Page, link: string) {
  await page.goto(link);
  await expect(page.getByRole('heading', { name: 'Hostile' })).toBeVisible();
  expect(await page.evaluate(() => (window as unknown as { inlineRan?: boolean }).inlineRan)).toBe(true);
  await page.getByRole('button', { name: 'Fetch' }).click();
  await page.getByRole('button', { name: 'Script' }).click();
  await expect.poll(() => page.evaluate(() => (window as unknown as { results: string[] }).results.length)).toBe(2);
}

// Posts the hostile app's form. Clicked from the page, since Playwright's
// own click would wait on the navigation the CSP blocks.
async function post(page: Page) {
  await page.evaluate(() => document.getElementById('post')!.click());
}

test("a hostile app can't fetch, load a script or post a form outside its origin", async ({ page, request }) => {
  const app = await deploy(request, hostileApp(outsideOrigin));
  await recordViolations(page);

  await tryEveryWayOut(page, app.link);
  const results = await page.evaluate(() => (window as unknown as { results: string[] }).results);
  expect(results.sort()).toEqual(['fetch blocked', 'script blocked']);
  await post(page);

  // Each was stopped by the CSP, and said so: the outside script, the
  // added one, the fetch and the form post. Browsers name the script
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
    .toEqual(['connect-src outside', 'form-action outside', 'script-src outside', 'script-src outside']);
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
// server every way.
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
  expect(results.sort()).toEqual(['fetch reached', 'script loaded']);
  expect(await page.evaluate(() => (window as unknown as { outsideScriptRan?: boolean }).outsideScriptRan)).toBe(true);
  await post(page);
  await expect(page).toHaveURL(`${outsideOrigin}/form`);

  expect(reached.sort()).toEqual(['GET /added.js', 'GET /fetch?leak=1', 'GET /static.js', 'POST /form']);
});

test('a normal app still works under its CSP, and its page has the strict headers', async ({ page, request }) => {
  // CRLF line endings throughout, so its inline script's hash only matches
  // after the newlines are normalised.
  const html = await readFile(new URL('../../testdata/sample-apps/todo-list-claude.html', import.meta.url), 'utf8');
  expect(html).toContain('\r\n');
  const app = await deploy(request, html);
  await recordViolations(page);
  const messages: string[] = [];
  page.on('console', (m) => messages.push(m.text()));

  const response = await page.goto(app.link);
  const headers = response!.headers();
  expect(headers['content-security-policy']).toMatch(/^default-src 'none'; script-src 'self' 'sha256-[A-Za-z0-9+/]{43}='; /);
  expect(headers['content-security-policy']).not.toContain('unsafe-eval');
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
