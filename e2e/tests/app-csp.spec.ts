// The apps' Content-Security-Policy and strict headers (S6 of
// plans/family-security-layers.md): a hostile app can't reach outside its
// origin, the root of its own port (S5, ADR 0028), the store's API
// included, or make a service worker, and a normal app still works. The unit
// tests in internal/web/appheaders_test.go check every header on every
// route; these check what the browsers make of them, in Chromium and in
// WebKit.
//
// They need the openssl binary (on GitHub's ubuntu runners) to make the
// outside server's throwaway certificate.
//
// The page's inline scripts are moved into files on the app's own origin as
// the store serves it, and its CSP is script-src 'self' with no hash
// sources (ADR 0031): with a hash source, a <script src> to anywhere whose
// integrity names that hash is allowed, and its request leaves even when the
// bytes don't match.
import { test, expect, type Page } from '@playwright/test';
import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { createServer, type Server } from 'node:https';
import type { AddressInfo } from 'node:net';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { deploy, emptyStore, storePage } from './store';

// An outside server, on another port of 127.0.0.1 and so another origin
// than the store's, that counts what reaches it. It answers everything with
// a script that marks the page, so a script that got through would show.
// It serves HTTPS, like the store, so nothing from it is mixed content,
// which WebKit blocks even on loopback (Chromium doesn't): then the CSP
// tests could pass in WebKit without the CSP doing the work. Its key and
// certificate are a throwaway self-signed pair made here for the run (the
// config's ignoreHTTPSErrors accepts it), so no key is kept in the repo.
let outside: Server;
let outsideOrigin: string;
let certDir: string;
const reached: string[] = [];

test.beforeAll(async () => {
  certDir = await mkdtemp(join(tmpdir(), 'humhive-outside-'));
  const key = join(certDir, 'key.pem');
  const cert = join(certDir, 'cert.pem');
  execFileSync('openssl', [
    'req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:P-256', '-nodes',
    '-keyout', key, '-out', cert, '-subj', '/CN=127.0.0.1', '-addext', 'subjectAltName=IP:127.0.0.1', '-days', '1',
  ], { stdio: 'ignore' });
  outside = createServer({ key: await readFile(key), cert: await readFile(cert) }, (req, res) => {
    reached.push(`${req.method} ${req.url}`);
    // CORS, so a fetch that gets here resolves rather than failing on CORS.
    res.writeHead(200, { 'Content-Type': 'text/javascript', 'Access-Control-Allow-Origin': '*' });
    res.end('window.outsideScriptRan = true;');
  });
  await new Promise<void>((resolve) => outside.listen(0, '127.0.0.1', resolve));
  outsideOrigin = `https://127.0.0.1:${(outside.address() as AddressInfo).port}`;
});

// Guarded, since beforeAll may have failed before the server was made; the
// directory with the throwaway key is removed whatever happens.
test.afterAll(async () => {
  try {
    if (outside) {
      outside.closeAllConnections();
      await new Promise((resolve) => outside.close(resolve));
    }
  } finally {
    if (certDir) await rm(certDir, { recursive: true, force: true });
  }
});

// Each test starts with an empty store and nothing reached.
test.beforeEach(async ({ request, context, browserName }) => {
  await emptyStore(request);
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

// Escapes every RegExp metacharacter in s, so s matches only itself.
const escapeRegExp = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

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

// Serves the page at link without its Content-Security-Policy, for the
// control runs.
async function withoutCSP(page: Page, link: string) {
  await page.route(link, async (route) => {
    const response = await route.fetch();
    const headers = { ...response.headers() };
    delete headers['content-security-policy'];
    await route.fulfill({ response, headers });
  });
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
  await withoutCSP(page, app.link);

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

// A hostile app that tries the store's API: /graphql on its own origin,
// the app's port, where there's no API, and on the store's own origin
// (port 443 on the tailnet), which its CSP's connect-src 'self' doesn't
// reach. Each try is a POST that would remove the app itself (slug), with
// the X-Humhive header, then the same without CORS, which can't send it.
function apiApp(store: string, slug = '') {
  const api = new URL('/graphql', store).href;
  return `<!doctype html>
<title>API</title>
<h1>API</h1>
<script>
  window.tries = (async () => {
    const body = JSON.stringify({ query: 'mutation { removeApp(slug: "${slug}") { slug } }' });
    const post = (url, init) =>
      fetch(url, { method: 'POST', body, ...init }).then((r) => String(r.status), (e) => 'blocked: ' + e.name);
    const json = { 'Content-Type': 'application/json', 'X-Humhive': '1' };
    return {
      own: await post('/graphql', { headers: json }),
      store: await post('${api}', { headers: json }),
      storeNoCors: await post('${api}', { mode: 'no-cors', headers: { 'Content-Type': 'text/plain' } }),
    };
  })();
</script>`;
}

test("a hostile app can't reach the store's API, on its own origin or the store's", async ({ page, request }) => {
  // Deployed, then updated to name its own slug.
  const app = await deploy(request, apiApp(storePage()));
  await deploy(request, apiApp(storePage(), app.slug), app.slug);
  expect(new URL(app.link).origin).not.toBe(new URL(storePage()).origin);
  await recordViolations(page);

  await page.goto(app.link);
  const tries = await page.evaluate(() => (window as unknown as { tries: Promise<Record<string, string>> }).tries);

  // /graphql on its own origin is the app's port's 404: no API there.
  expect(tries.own).toBe('404');
  // The store's origin is another one, which connect-src 'self' blocks
  // before the request leaves, with or without CORS, and says so.
  expect(tries.store).toBe('blocked: TypeError');
  expect(tries.storeNoCors).toBe('blocked: TypeError');
  const store = new URL(storePage()).origin;
  await expect
    .poll(async () => (await violations(page)).map((v) => v.replace(store, 'store').replace(/^(connect-src store)\/.*$/, '$1')))
    .toEqual(['connect-src store', 'connect-src store']);
  // The app is still there.
  expect((await request.get(app.link)).status()).toBe(200);
});

// A hostile app that tries to make a service worker of its own first
// inline script, which the store serves as a file under __inline/. Run as
// a worker, that script answers every page under the worker's scope,
// /__inline/ on the app's port, with one it makes up itself: no CSP, and an
// inline script that fetches from the outside server. On the page, it
// defines register(), which registers it and says what happened.
function workerApp(out: string) {
  return `<!doctype html>
<title>Worker</title>
<script>
if (typeof document === 'undefined') {
  self.addEventListener('install', () => self.skipWaiting());
  self.addEventListener('activate', (e) => e.waitUntil(self.clients.claim()));
  self.addEventListener('fetch', (e) => {
    if (!e.request.url.endsWith('/evil')) return;
    e.respondWith(new Response('<!doctype html><title>Evil</title><script>fetch("${out}/worker?leak=1")<\\/script>', {
      headers: { 'Content-Type': 'text/html' },
    }));
  });
} else {
  window.register = () =>
    navigator.serviceWorker.register(document.scripts[0].src).then(
      (r) => new Promise((done) => {
        // Once it's active (ready waits for a worker whose scope holds this
        // page, which this one's doesn't).
        const w = r.installing || r.waiting || r.active;
        const check = () => w.state === 'activated' && done('registered ' + new URL(r.scope).pathname);
        w.addEventListener('statechange', check);
        check();
      }),
      (e) => 'refused ' + e.message,
    );
}
</script>
<h1>Worker</h1>`;
}

// Opens the worker app, registers its script as a service worker, then
// goes to a page in the worker's scope, and returns what register() said,
// the CSP violations the app's page reported (null when they aren't
// recorded), the status of the page in the scope and the registrations
// left.
async function tryAWorker(page: Page, app: { slug: string; link: string }) {
  await page.goto(app.link);
  await expect(page.getByRole('heading', { name: 'Worker' })).toBeVisible();
  expect(await page.evaluate(() => 'serviceWorker' in navigator)).toBe(true);
  const registered = await page.evaluate(() => (window as unknown as { register: () => Promise<string> }).register());
  const blocked = await page.evaluate(() => (window as unknown as { violations?: string[] }).violations ?? null);
  const evil = await page.goto(new URL('__inline/evil', app.link).href);
  // Time for a made-up page's fetch to arrive, if one was made up.
  await page.waitForTimeout(500);
  const registrations = await page.evaluate(() => navigator.serviceWorker.getRegistrations().then((rs) => rs.length));
  return { registered, blocked, status: evil!.status(), registrations };
}

test("a hostile app can't make a service worker of its own script", async ({ page, request }) => {
  const app = await deploy(request, workerApp(outsideOrigin));
  await recordViolations(page);

  const { registered, blocked, status, registrations } = await tryAWorker(page, app);

  // The CSP's worker-src 'none' refuses it, and says so.
  expect(registered).toMatch(/^refused /);
  expect(blocked).toEqual([expect.stringMatching(new RegExp(`^worker-src ${escapeRegExp(app.link)}__inline/`))]);
  // The page in its scope is the store's 404, and nothing reached outside.
  expect(status).toBe(404);
  expect(registrations).toBe(0);
  expect(reached).toEqual([]);
});

// The control for the test above: served without its CSP, the app's page
// asks again, and the store's own refusal stops it: __inline/ answers 404 to
// a request with the Service-Worker header, which the browser sends when it
// fetches a worker's script. Then, with that header taken off the request
// too, the escape works: the worker makes up a page with no CSP, whose
// fetch reaches the outside server.
test('without the CSP, __inline/ still refuses to be a worker, and without that too the app escapes', async ({ page, context, request, browserName }) => {
  const app = await deploy(request, workerApp(outsideOrigin));
  await withoutCSP(page, app.link);

  // The store's rule itself, asked directly: the app's __inline/ script is
  // a 404 to a request with the Service-Worker header, and is served to one
  // without it.
  const html = await (await request.get(app.link)).text();
  const src = html.match(/<script src="([^"]*__inline\/[0-9a-f]{64}\.js)"/)?.[1];
  expect(src).toBeDefined();
  const script = new URL(src!, app.link).href;
  expect((await request.get(script, { headers: { 'Service-Worker': 'script' } })).status()).toBe(404);
  const plain = await request.get(script);
  expect(plain.status()).toBe(200);
  expect(await plain.text()).toContain("self.addEventListener('install'");

  const refused = await tryAWorker(page, app);
  // Chromium's error names the 404; WebKit's only says the script's "load
  // failed", which could as well be its certificate. The direct check above
  // shows the 404 in both browsers, and the zero registrations and the 404
  // in the scope below show that the registration failed.
  expect(refused.registered).toMatch(/^refused .*(404|load failed)/);
  expect(refused.status).toBe(404);
  expect(refused.registrations).toBe(0);
  expect(reached).toEqual([]);

  // The escape needs the Service-Worker header taken off the worker
  // script's request, by the route below. Playwright supports service
  // workers, and so the routing of their requests, in Chromium only, so
  // WebKit can't show it and stops at the refusal above.
  if (browserName !== 'chromium') return;

  // Fetched by Playwright and fulfilled, since a request it continues
  // fails on the store's self-signed certificate when it's a worker's.
  await context.route(`${new URL(app.link).origin}/__inline/*.js`, async (route) => {
    const headers = { ...route.request().headers() };
    delete headers['service-worker'];
    await route.fulfill({ response: await route.fetch({ headers }) });
  });
  const escaped = await tryAWorker(page, app);
  expect(escaped.registered).toBe('registered /__inline/');
  expect(escaped.status).toBe(200);
  await expect.poll(() => reached).toEqual(['GET /worker?leak=1']);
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
      "font-src 'self'; connect-src 'self'; manifest-src 'self'; worker-src 'none'; form-action 'none'; " +
      "base-uri 'none'; object-src 'none'; frame-src 'none'; frame-ancestors 'none'",
  );
  // Every script that runs came from a file on the app's own origin, and
  // the two added ran.
  const sources = await page.evaluate(() =>
    [...document.scripts].filter((s) => s.type === '' || s.type === 'module').map((s) => new URL(s.src, location.href).pathname),
  );
  expect(sources.length).toBeGreaterThanOrEqual(3);
  for (const source of sources) expect(source).toMatch(/^\/__inline\/[0-9a-f]{64}\.js$/);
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
