import { test, expect, type BrowserContext, type Page } from '@playwright/test';
import { deploy, emptyStore, storePage } from './store';

// The store's cookie rules (the family plan's S7, ADR 0029). Cookies ignore
// ports, so every app on the store's node shares the store's cookies, and
// an app can read, overwrite and flood them. So the store sets no cookies
// at all, keeps no session in one, and takes a browser's full cookie jar on
// every request, up to Go's default 1 MiB header limit (ADR 0037). These
// tests are the proof of those security requirements until the quality
// suite exists (ADR 0030).
//
// How big the jar gets depends on the browser. Measured: Chromium keeps at
// most 180 cookies per site, so a jar of 4 KiB cookies tops out at about
// 720 KiB, under the limit. Playwright's WebKit (libsoup, on Linux) kept
// all of the 3000 cookies of 4 KiB it was given: 250 make a Cookie header
// of about 1001 KiB, which the store still answers; 400 make about
// 1.56 MiB, which it answers with 431; 3000 got the connection reset.
// Whether the iPhone's Safari caps it is unconfirmed (Apple publishes no
// limit). ADR 0037 accepts that WebKit risk.

test.beforeEach(async ({ request }) => emptyStore(request));

// Every cookie's name and value together, the most a browser takes.
const cookieSize = 4096;

// The flooding app: on load, it sets count cookies of cookieSize bytes,
// then writes how many it can read back, and how long document.cookie is,
// into its page. Half are host-only and half name the store's host in
// Domain=. On a real tailnet that would be the tailnet,
// Domain=<tailnet>.ts.net, which every host on it receives; here every
// address is 127.0.0.1, an IP address, where browsers take Domain= only as
// the host itself, so those cookies are host-only too. Cookies ignore
// ports, so either way the store's port and every app's get them all.
function floodApp(name: string, count: number): string {
  return `<!doctype html><title>${name}</title><h1>Flood</h1><pre id="out"></pre>
<script>
for (let i = 0; i < ${count}; i++) {
  const cookie = 'flood' + String(i).padStart(4, '0');
  const domain = i % 2 ? '; Domain=' + location.hostname : '';
  document.cookie = cookie + '=' + 'x'.repeat(${cookieSize} - cookie.length) + '; Path=/; Max-Age=3600' + domain;
}
const jar = document.cookie;
document.getElementById('out').textContent = JSON.stringify({ cookies: jar.split('; ').length, bytes: jar.length });
</script>`;
}

// Opens the flooding app, which sets count cookies, and returns what the
// jar kept, as the app read it back.
async function flood(page: Page, link: string): Promise<{ cookies: number; bytes: number }> {
  await page.goto(link);
  const out = page.locator('#out');
  await expect(out).not.toBeEmpty();
  return JSON.parse((await out.textContent())!) as { cookies: number; bytes: number };
}

// Opens the store page and waits for it to list the apps named, which
// takes the page's scripts and a GraphQL call.
async function expectListed(page: Page, names: string[]) {
  await page.goto(storePage());
  await expect(page.getByText('Signed in as Gman', { exact: true })).toBeVisible({ timeout: 30_000 });
  for (const name of names) {
    await expect(page.getByRole('link', { name: `Open ${name}`, exact: true })).toBeVisible({ timeout: 30_000 });
  }
}

// Records, for every request the context sends from now on, the length of
// its Cookie header, by origin and path. The header is read asynchronously,
// so call the function it returns to wait for every read before looking.
function recordCookieSizes(context: BrowserContext): () => Promise<Record<string, number>> {
  const sent: Record<string, number> = {};
  const reads: Promise<void>[] = [];
  context.on('request', (r) => {
    const url = new URL(r.url());
    reads.push(
      r.headerValue('cookie').then(
        (cookie) => void (sent[url.origin + url.pathname] = cookie?.length ?? 0),
        () => undefined,
      ),
    );
  });
  return async () => {
    await Promise.all(reads);
    return sent;
  };
}

test('the store sets no cookies, from its server or its page', async ({ page, context, request }, testInfo) => {
  test.setTimeout(60_000);
  const app = await deploy(request, `<!doctype html><title>Plain ${testInfo.project.name}</title><h1>Plain</h1>`);
  // Every Set-Cookie header any response in the browser carries. The
  // header is read asynchronously (response.headers() leaves Set-Cookie
  // out), so every read is kept, and awaited before the check.
  const setCookies: string[] = [];
  const reads: Promise<void>[] = [];
  context.on('response', (response) => {
    reads.push(
      response.headerValue('set-cookie').then(
        (header) => void (header && setCookies.push(`${response.url()}: ${header}`)),
        () => undefined,
      ),
    );
  });

  // The store page loads its scripts, calls the API and lists the app,
  // which then opens.
  await expectListed(page, [app.name]);
  await page.goto(app.link);
  await expect(page.getByRole('heading', { name: 'Plain' })).toBeVisible();
  // Every response is in before the reads are awaited.
  await page.waitForLoadState('networkidle');

  await Promise.all(reads);
  expect(reads.length).toBeGreaterThan(0);
  expect(setCookies).toEqual([]);
  // Neither did the page's scripts set any: the jar is empty.
  expect(await context.cookies()).toEqual([]);
});

test("an app that floods the cookie jar doesn't break the store or other apps", async ({ page, context, request }, testInfo) => {
  test.setTimeout(120_000);
  const browser = testInfo.project.name;
  // Chromium keeps at most 180 cookies per site, so the app asks for more
  // and the jar is as full as it gets. WebKit keeps them all, so the app
  // asks for as many as fit under Go's default 1 MiB header limit, about
  // 960 KiB; the next test goes past it.
  const asked = browser === 'webkit' ? 240 : 300;
  const other = await deploy(request, `<!doctype html><title>Other ${browser}</title><h1>Other</h1>`);
  const flooder = await deploy(request, floodApp(`Flood ${browser}`, asked));

  // The flooding app fills the jar.
  const filled = await flood(page, flooder.link);
  if (browser === 'webkit') {
    expect(filled.cookies).toBe(asked);
    expect(filled.bytes).toBeGreaterThan(900 * 1024);
  } else {
    // Chromium evicts down to 150 once a site passes 180.
    expect(filled.cookies).toBeGreaterThanOrEqual(150);
    expect(filled.cookies).toBeLessThanOrEqual(180);
    expect(filled.bytes).toBeGreaterThan(filled.cookies * cookieSize);
  }
  expect(await context.cookies(storePage())).toHaveLength(filled.cookies);

  // Every request to the store and the other app now carries the jar, and
  // still gets its answer: the store page loads, calls the API and lists
  // both apps, and the other app opens.
  const sent = recordCookieSizes(context);
  await expectListed(page, [other.name, flooder.name]);
  await page.goto(other.link);
  await expect(page.getByRole('heading', { name: 'Other' })).toBeVisible();
  const sizes = await sent();
  for (const url of [storePage(), new URL('/graphql', storePage()).href, other.link]) {
    expect(sizes[url], `the Cookie header sent to ${url}`).toBe(filled.bytes);
  }
  // The jar is as it was: the store cleared no cookie either.
  expect(await context.cookies(storePage())).toHaveLength(filled.cookies);
});

test('in WebKit, a jar past the header limit locks the store and the apps out (accepted, ADR 0037)', async ({ page, context, request }, testInfo) => {
  test.skip(testInfo.project.name !== 'webkit', 'Chromium keeps at most 180 cookies per site, under the limit');
  test.setTimeout(120_000);
  // 400 cookies of 4 KiB: a Cookie header of about 1.56 MiB, past Go's
  // default 1 MiB header limit.
  const asked = 400;
  const other = await deploy(request, `<!doctype html><title>Other webkit</title><h1>Other</h1>`);
  const flooder = await deploy(request, floodApp('Flood webkit', asked));

  const filled = await flood(page, flooder.link);
  expect(filled.cookies).toBe(asked);
  expect(filled.bytes).toBeGreaterThan(1.5 * 1024 * 1024);

  // The store and every app now answer this browser 431, until the
  // person clears the site's data.
  for (const url of [storePage(), other.link, flooder.link]) {
    const response = await page.goto(url);
    expect(response?.status(), url).toBe(431);
  }
  await context.clearCookies();
  const response = await page.goto(other.link);
  expect(response?.status()).toBe(200);
  await expect(page.getByRole('heading', { name: 'Other' })).toBeVisible();
});
