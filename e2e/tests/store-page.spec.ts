import { test, expect, type APIRequestContext } from '@playwright/test';

// The store page's address on the local tailnet, like https://127.0.0.1:41234/
// (see playwright.config.ts).
function storePage(): string {
  const url = process.env.HUMHIVE_STORE;
  if (!url) throw new Error('HUMHIVE_STORE is not set: did humhive serve start?');
  return url;
}

type App = { slug: string; name: string; link: string };

// Deploys an app through the GraphQL API, as `humhive mcp` does: a
// multipart upload with the X-Humhive header. Given a slug, it updates that
// app instead of adding one.
async function deploy(request: APIRequestContext, html: string, slug?: string) {
  const response = await request.post(new URL('/graphql', storePage()).href, {
    headers: { 'X-Humhive': '1' },
    multipart: {
      operations: JSON.stringify({
        query: 'mutation ($file: Upload!, $slug: String) { deployApp(file: $file, slug: $slug) { slug name link } }',
        variables: { file: null, slug: slug ?? null },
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
  return body.data.deployApp as App;
}

// Removes the app with the slug through the GraphQL API, as `humhive mcp`
// does.
async function remove(request: APIRequestContext, slug: string) {
  const response = await request.post(new URL('/graphql', storePage()).href, {
    headers: { 'X-Humhive': '1' },
    data: { query: 'mutation ($slug: String!) { removeApp(slug: $slug) { slug name link } }', variables: { slug } },
  });
  expect(response.ok(), await response.text()).toBeTruthy();
  const body = await response.json();
  expect(body.errors).toBeUndefined();
  return body.data.removeApp as App;
}

// Each test starts with an empty store, whichever browser ran before it on
// the same store: the page builds only the cards near the screen, so on the
// iPhone's small screen an app far down the list has no link to find yet.
test.beforeEach(async ({ request }) => {
  const response = await request.post(new URL('/graphql', storePage()).href, {
    headers: { 'X-Humhive': '1' },
    data: { query: '{ apps { slug } }' },
  });
  expect(response.ok(), await response.text()).toBeTruthy();
  const body = await response.json();
  expect(body.errors).toBeUndefined();
  for (const { slug } of body.data.apps as { slug: string }[]) await remove(request, slug);
});

test('the store page lists a deployed app, and opens it, without leaving the store', async ({ page, context, request }, testInfo) => {
  // The apps' names say which browser deployed them, for readable failures.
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

test('the store page shows an update and a removal after a reload', async ({ page, context, request }, testInfo) => {
  const browser = testInfo.project.name;
  // Stays listed throughout, so a reload that shows it has loaded the list.
  // It and the updated app are first and second, near the top on any screen.
  const kept = await deploy(request, `<!doctype html><title>Kept ${browser}</title>`);
  const todo = await deploy(request, `<!doctype html><title>Todo before ${browser}</title><h1>Before</h1>`);

  await page.goto(storePage());
  await expect(page.getByRole('link', { name: `Open ${todo.name}`, exact: true })).toBeVisible({ timeout: 30_000 });

  // An update with the slug renames the app and keeps its link.
  const updated = await deploy(request, `<!doctype html><title>Todo after ${browser}</title><h1>After</h1>`, todo.slug);
  expect(updated).toEqual({ slug: todo.slug, name: `Todo after ${browser}`, link: todo.link });

  await page.reload();
  const link = page.getByRole('link', { name: `Open ${updated.name}`, exact: true });
  await expect(link).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole('link', { name: `Open ${todo.name}`, exact: true })).toHaveCount(0);

  // The renamed app's link is the same one, and opens the new version.
  await expect(link).toHaveAttribute('href', todo.link);
  const app = await context.newPage();
  await app.goto(todo.link);
  await expect(app.getByRole('heading', { name: 'After' })).toBeVisible();
  await app.close();

  // A removed app leaves the list, and its link stops opening.
  expect(await remove(request, todo.slug)).toEqual(updated);

  await page.reload();
  await expect(page.getByRole('link', { name: `Open ${kept.name}`, exact: true })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole('link', { name: `Open ${updated.name}`, exact: true })).toHaveCount(0);
  const gone = await request.get(todo.link);
  expect(gone.status()).toBe(404);
});
