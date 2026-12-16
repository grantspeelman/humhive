import { test, expect, type APIRequestContext } from '@playwright/test';

// The store page's address on the local tailnet, like https://127.0.0.1:41234/
// (see playwright.config.ts).
function storePage(): string {
  const url = process.env.HUMHIVE_STORE;
  if (!url) throw new Error('HUMHIVE_STORE is not set: did humhive serve start?');
  return url;
}

// Deploys an app through the GraphQL API, as `humhive mcp` does: a
// multipart upload with the X-Humhive header.
async function deploy(request: APIRequestContext, html: string) {
  const response = await request.post(new URL('/graphql', storePage()).href, {
    headers: { 'X-Humhive': '1' },
    multipart: {
      operations: JSON.stringify({
        query: 'mutation ($file: Upload!) { deployApp(file: $file) { slug name link } }',
        variables: { file: null },
      }),
      // Not "0": JavaScript puts integer keys first, and the spec wants
      // operations first.
      map: JSON.stringify({ file: ['variables.file'] }),
      file: { name: 'app.html', mimeType: 'text/html', buffer: Buffer.from(html) },
    },
  });
  expect(response.ok(), await response.text()).toBeTruthy();
  const body = await response.json();
  expect(body.errors).toBeUndefined();
  return body.data.deployApp as { slug: string; name: string; link: string };
}

test('the store page lists a deployed app, and opens it, without leaving the store', async ({ page, context, request }, testInfo) => {
  // Each browser's run shares the one store, so its apps get their own names.
  const browser = testInfo.project.name;
  const origin = new URL(storePage()).origin;
  // Every request any page in the browser makes, the app's tab included.
  const requests: string[] = [];
  context.on('request', (r) => requests.push(r.url()));

  const todo = await deploy(request, `<!doctype html><title>Todo ${browser}</title><h1>My todos</h1>`);
  expect(todo.link).toBe(`${origin}/apps/${todo.slug}/`);
  // A name with characters the bundled fonts lack, which Flutter would
  // otherwise fetch fonts for from fonts.gstatic.com.
  const other = await deploy(request, `<!doctype html><title>Café ✅ 日本 ${browser}</title>`);

  await page.goto(storePage());

  const link = page.getByRole('link', { name: `Open ${todo.name}`, exact: true });
  await expect(link).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole('link', { name: `Open ${other.name}`, exact: true })).toBeVisible();

  // The link opens the app in a new tab.
  const store = page.url();
  // Every navigation the store's tab makes from here on: there should be none.
  const navigations: string[] = [];
  page.on('framenavigated', (frame) => {
    if (frame === page.mainFrame()) navigations.push(frame.url());
  });
  const opened = context.waitForEvent('page');
  await link.click();
  const app = await opened;
  await app.waitForLoadState();
  await expect(app).toHaveURL(todo.link);
  await expect(app.getByRole('heading', { name: 'My todos' })).toBeVisible();

  // ...and the store's tab stays on the store page, with the app open in
  // just the one new tab.
  expect(navigations).toEqual([]);
  expect(page.url()).toBe(store);
  await expect(link).toBeVisible();
  expect(context.pages()).toHaveLength(2);

  // Nothing went to another host: not CanvasKit from Google's CDN, not
  // fonts from fonts.gstatic.com.
  const elsewhere = requests.filter((url) => {
    const { protocol } = new URL(url);
    return protocol !== 'data:' && protocol !== 'blob:' && new URL(url).origin !== origin;
  });
  expect(elsewhere).toEqual([]);
  // The one CanvasKit the store ships, the full one, which the iPhone's
  // Safari loads too (frontend/web/flutter_bootstrap.js).
  const canvaskit = requests.filter((url) => new URL(url).pathname.startsWith('/canvaskit/'));
  expect(canvaskit).toContain(`${origin}/canvaskit/canvaskit.wasm`);
  expect(canvaskit.filter((url) => !/\/canvaskit\/canvaskit\.(js|wasm)$/.test(url))).toEqual([]);
  expect(requests.length).toBeGreaterThan(0);
});
