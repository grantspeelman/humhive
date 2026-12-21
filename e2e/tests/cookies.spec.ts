import { test, expect, type Page } from '@playwright/test';
import { deploy, emptyStore, storePage } from './store';

// The store's cookie rules (the family plan's S7, ADR 0029). Cookies ignore
// ports, so every app on the store's node shares the store's cookies, and
// an app can read, overwrite and flood them. So the store sets no cookies
// at all, keeps no session in one, and takes a browser's full cookie jar on
// every request. These tests are the proof of those security requirements
// until the quality suite exists (ADR 0030).

test.beforeEach(async ({ request }) => emptyStore(request));

// A browser's full jar for one site: Chromium and Firefox keep at most 180
// cookies per site, each a name and value of up to 4096 bytes.
const jarSize = 180;
const cookieSize = 4096;

// The flooding app: on load, it fills the site's cookie jar with jarSize
// cookies of cookieSize bytes, then writes how many it can read back, and
// how long document.cookie is, into its page. Half are host-only and half
// name the store's host in Domain=. On a real tailnet that would be the
// tailnet, Domain=<tailnet>.ts.net, which every host on it receives; here
// every address is 127.0.0.1, an IP address, where browsers take Domain=
// only as the host itself, so those cookies are host-only too. Cookies
// ignore ports, so either way the store's port and every app's get them
// all.
function floodApp(name: string): string {
  return `<!doctype html><title>${name}</title><h1>Flood</h1><pre id="out"></pre>
<script>
for (let i = 0; i < ${jarSize}; i++) {
  const cookie = 'flood' + String(i).padStart(3, '0');
  const domain = i % 2 ? '; Domain=' + location.hostname : '';
  document.cookie = cookie + '=' + 'x'.repeat(${cookieSize} - cookie.length) + '; Path=/; Max-Age=3600' + domain;
}
const jar = document.cookie;
document.getElementById('out').textContent = JSON.stringify({ cookies: jar.split('; ').length, bytes: jar.length });
</script>`;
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

test('the store sets no cookies, from its server or its page', async ({ page, context, request }, testInfo) => {
  test.setTimeout(60_000);
  const app = await deploy(request, `<!doctype html><title>Plain ${testInfo.project.name}</title><h1>Plain</h1>`);
  // Every Set-Cookie header any response in the browser carries.
  const setCookies: string[] = [];
  context.on('response', async (response) => {
    const header = await response.headerValue('set-cookie').catch(() => null);
    if (header) setCookies.push(`${response.url()}: ${header}`);
  });

  // The store page loads its scripts, calls the API and lists the app,
  // which then opens.
  await expectListed(page, [app.name]);
  await page.goto(app.link);
  await expect(page.getByRole('heading', { name: 'Plain' })).toBeVisible();

  expect(setCookies).toEqual([]);
  // Neither did the page's scripts set any: the jar is empty.
  expect(await context.cookies()).toEqual([]);
});

test("an app that floods the cookie jar doesn't break the store or other apps", async ({ page, context, request }, testInfo) => {
  test.setTimeout(120_000);
  const browser = testInfo.project.name;
  const other = await deploy(request, `<!doctype html><title>Other ${browser}</title><h1>Other</h1>`);
  const flood = await deploy(request, floodApp(`Flood ${browser}`));

  // The flooding app fills the jar.
  await page.goto(flood.link);
  const out = page.locator('#out');
  await expect(out).not.toBeEmpty();
  const filled = JSON.parse((await out.textContent())!) as { cookies: number; bytes: number };
  expect(filled.cookies).toBe(jarSize);
  expect(filled.bytes).toBeGreaterThan(700 * 1024);
  expect(await context.cookies(storePage())).toHaveLength(jarSize);

  // Every request to the store and the other app now carries the full jar,
  // and still gets its answer: the store page loads, calls the API and
  // lists both apps, and the other app opens.
  const sent: Record<string, number> = {};
  context.on('request', async (r) => {
    const cookie = await r.headerValue('cookie').catch(() => null);
    sent[new URL(r.url()).origin + new URL(r.url()).pathname] = cookie?.length ?? 0;
  });
  await expectListed(page, [other.name, flood.name]);
  await page.goto(other.link);
  await expect(page.getByRole('heading', { name: 'Other' })).toBeVisible();
  for (const url of [storePage(), new URL('/graphql', storePage()).href, other.link]) {
    expect(sent[url], `the Cookie header sent to ${url}`).toBeGreaterThan(700 * 1024);
  }
  // The jar is still full: the store cleared no cookie either.
  expect(await context.cookies(storePage())).toHaveLength(jarSize);
});
