import { test, expect, type BrowserContext, type Page } from '@playwright/test';
import { deploy, emptyStore, storePage } from './store';

test.beforeEach(async ({ request }) => emptyStore(request));

const maxCookieSize = 4096;
// Measured: Chromium keeps at most 180 cookies per site and evicts down to 150; WebKit (libsoup) keeps them all.
const chromiumCookieCap = 180;
const chromiumCookiesAfterEviction = 150;
const moreThanChromiumKeeps = 300;
const cookiesUnderOneMiB = 240;
const cookiesOverOneMiB = 400;

// Half the cookies set Domain= (the node and its subdomains on a real tailnet; host-only on 127.0.0.1); cookies ignore ports, so the store and every app get them all.
function floodApp(name: string, count: number): string {
  return `<!doctype html><title>${name}</title><h1>Flood</h1><pre id="out"></pre>
<script>
for (let i = 0; i < ${count}; i++) {
  const cookie = 'flood' + String(i).padStart(4, '0');
  const domain = i % 2 ? '; Domain=' + location.hostname : '';
  document.cookie = cookie + '=' + 'x'.repeat(${maxCookieSize} - cookie.length) + '; Path=/; Max-Age=3600' + domain;
}
const jar = document.cookie;
document.getElementById('out').textContent = JSON.stringify({ cookies: jar.split('; ').length, bytes: jar.length });
</script>`;
}

async function floodAndReadBackJar(page: Page, link: string): Promise<{ cookies: number; bytes: number }> {
  await page.goto(link);
  const out = page.locator('#out');
  await expect(out).not.toBeEmpty();
  return JSON.parse((await out.textContent())!) as { cookies: number; bytes: number };
}

async function expectStoreListsApps(page: Page, names: string[]) {
  await page.goto(storePage());
  await expect(page.getByText('Signed in as Gman', { exact: true })).toBeVisible({ timeout: 30_000 });
  for (const name of names) {
    await expect(page.getByRole('link', { name: `Open ${name}`, exact: true })).toBeVisible({ timeout: 30_000 });
  }
}

// Headers are read asynchronously, so the returned function awaits every read before answering.
function recordCookieHeaderLengths(context: BrowserContext): () => Promise<Record<string, number>> {
  const lengthByUrl: Record<string, number> = {};
  const reads: Promise<void>[] = [];
  context.on('request', (r) => {
    const url = new URL(r.url());
    reads.push(
      r.headerValue('cookie').then(
        (cookie) => void (lengthByUrl[url.origin + url.pathname] = cookie?.length ?? 0),
        () => undefined,
      ),
    );
  });
  return async () => {
    await Promise.all(reads);
    return lengthByUrl;
  };
}

test('the store sets no cookies, from its server or its page', async ({ page, context, request }, testInfo) => {
  test.setTimeout(60_000);
  const app = await deploy(request, `<!doctype html><title>Plain ${testInfo.project.name}</title><h1>Plain</h1>`);
  const setCookies: string[] = [];
  const setCookieReads: Promise<void>[] = [];
  context.on('response', (response) => {
    // response.headers() leaves Set-Cookie out, so read it asynchronously and await the reads before checking.
    setCookieReads.push(
      response.headerValue('set-cookie').then(
        (header) => void (header && setCookies.push(`${response.url()}: ${header}`)),
        () => undefined,
      ),
    );
  });

  await expectStoreListsApps(page, [app.name]);
  await page.goto(app.link);
  await expect(page.getByRole('heading', { name: 'Plain' })).toBeVisible();
  await page.waitForLoadState('networkidle');

  await Promise.all(setCookieReads);
  expect(setCookieReads.length).toBeGreaterThan(0);
  expect(setCookies).toEqual([]);
  expect(await context.cookies()).toEqual([]);
});

test("an app that floods the cookie jar up to the 1 MiB header limit doesn't break the store or other apps", async ({ page, context, request }, testInfo) => {
  test.setTimeout(120_000);
  const browser = testInfo.project.name;
  const asked = browser === 'webkit' ? cookiesUnderOneMiB : moreThanChromiumKeeps;
  const other = await deploy(request, `<!doctype html><title>Other ${browser}</title><h1>Other</h1>`);
  const flooder = await deploy(request, floodApp(`Flood ${browser}`, asked));

  const filled = await floodAndReadBackJar(page, flooder.link);
  if (browser === 'webkit') {
    expect(filled.cookies).toBe(asked);
    expect(filled.bytes).toBeGreaterThan(900 * 1024);
  } else {
    expect(filled.cookies).toBeGreaterThanOrEqual(chromiumCookiesAfterEviction);
    expect(filled.cookies).toBeLessThanOrEqual(chromiumCookieCap);
    expect(filled.bytes).toBeGreaterThan(filled.cookies * maxCookieSize);
  }
  expect(await context.cookies(storePage())).toHaveLength(filled.cookies);

  const cookieHeaderLengths = recordCookieHeaderLengths(context);
  await expectStoreListsApps(page, [other.name, flooder.name]);
  await page.goto(other.link);
  await expect(page.getByRole('heading', { name: 'Other' })).toBeVisible();
  const lengthByUrl = await cookieHeaderLengths();
  for (const url of [storePage(), new URL('/graphql', storePage()).href, other.link]) {
    expect(lengthByUrl[url], `the Cookie header sent to ${url}`).toBe(filled.bytes);
  }
  expect(await context.cookies(storePage()), 'the store cleared no cookie').toHaveLength(filled.cookies);
});

test('in WebKit, a jar past the header limit locks the store and the apps out until cleared (accepted, ADR 0037)', async ({ page, context, request }, testInfo) => {
  test.skip(testInfo.project.name !== 'webkit', `Chromium keeps at most ${chromiumCookieCap} cookies per site, under the limit`);
  test.setTimeout(120_000);
  const other = await deploy(request, `<!doctype html><title>Other webkit</title><h1>Other</h1>`);
  const flooder = await deploy(request, floodApp('Flood webkit', cookiesOverOneMiB));

  const filled = await floodAndReadBackJar(page, flooder.link);
  expect(filled.cookies).toBe(cookiesOverOneMiB);
  expect(filled.bytes).toBeGreaterThan(1.5 * 1024 * 1024);

  for (const url of [storePage(), other.link, flooder.link]) {
    const response = await page.goto(url);
    expect(response?.status(), url).toBe(431);
  }
  await context.clearCookies();
  const response = await page.goto(other.link);
  expect(response?.status()).toBe(200);
  await expect(page.getByRole('heading', { name: 'Other' })).toBeVisible();
});
