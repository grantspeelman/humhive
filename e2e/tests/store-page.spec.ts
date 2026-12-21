import { test, expect, type BrowserContext, type Frame, type Locator, type Page } from '@playwright/test';
import { deploy, emptyStore, remove, storePage } from './store';

// Each test starts with an empty store, whichever browser ran before it on
// the same store: the page builds only the cards near the screen, so on the
// iPhone's small screen an app far down the list has no link to find yet.
test.beforeEach(async ({ request }) => emptyStore(request));

// Clicks an app's link on the store page and returns the app's new tab,
// once it has loaded the app's address.
async function openFromStore(page: Page, context: BrowserContext, link: Locator, url: string) {
  const store = page.url();
  // The link opens the app in a new tab, so the store's tab stays on the
  // store page, with the app open in just the one new tab. Every navigation
  // the store's tab makes from the click on: there should be none.
  const navigations: string[] = [];
  const onNavigation = (frame: Frame) => {
    if (frame === page.mainFrame()) navigations.push(frame.url());
  };
  page.on('framenavigated', onNavigation);
  try {
    const opened = context.waitForEvent('page');
    await link.click();
    const app = await opened;
    await app.waitForLoadState();
    await expect(app).toHaveURL(url);

    expect(navigations).toEqual([]);
    expect(page.url()).toBe(store);
    await expect(link).toBeVisible();
    expect(context.pages()).toHaveLength(2);
    return app;
  } finally {
    page.off('framenavigated', onNavigation);
  }
}

test('an app goes through the whole loop: deployed, listed, opened, updated and removed', async ({ page, context, request }, testInfo) => {
  // Three loads of the store page, each of which can take a while in a slow
  // browser, plus two app tabs.
  test.setTimeout(120_000);
  // The apps' names say which browser deployed them, for readable failures.
  const browser = testInfo.project.name;
  const origin = new URL(storePage()).origin;
  // Every request any page in the browser makes, the apps' tabs included.
  const requests: string[] = [];
  context.on('request', (r) => requests.push(r.url()));

  // Stays listed throughout, so a reload that shows it has loaded the list.
  // Its name has characters the bundled fonts lack, which Flutter would
  // otherwise fetch fonts for from fonts.gstatic.com. The list is in the
  // order the apps were deployed, so it and the app the test follows are
  // first and second, near the top on any screen.
  const kept = await deploy(request, `<!doctype html><title>Café ✅ 日本 ${browser}</title>`);

  // Deployed through GraphQL, as `humhive mcp` does.
  const todo = await deploy(request, `<!doctype html><title>Todo before ${browser}</title><h1>Before</h1>`);
  // It's at the root of a port of its own, an origin apart from the store
  // page's.
  expect(todo.link).toMatch(/^https:\/\/127\.0\.0\.1:\d+\/$/);
  const appOrigin = new URL(todo.link).origin;
  expect(appOrigin).not.toBe(origin);

  // The store page lists both apps, and shows who you're signed in as: at
  // the e2e build's local tailnet's address everyone is its owner, Gman.
  await page.goto(storePage());
  await expect(page.getByText('Signed in as Gman', { exact: true })).toBeVisible({ timeout: 30_000 });
  const link = page.getByRole('link', { name: `Open ${todo.name}`, exact: true });
  await expect(link).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole('link', { name: `Open ${kept.name}`, exact: true })).toBeVisible();

  // The app opens from the store page's link.
  const before = await openFromStore(page, context, link, todo.link);
  await expect(before.getByRole('heading', { name: 'Before' })).toBeVisible();
  await before.close();

  // An update with the slug renames the app and keeps its link.
  const updated = await deploy(request, `<!doctype html><title>Todo after ${browser}</title><h1>After</h1>`, todo.slug);
  expect(updated).toEqual({ slug: todo.slug, name: `Todo after ${browser}`, link: todo.link });

  // After a reload the store page shows the new name, not the old one...
  await page.reload();
  const updatedLink = page.getByRole('link', { name: `Open ${updated.name}`, exact: true });
  await expect(updatedLink).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole('link', { name: `Open ${todo.name}`, exact: true })).toHaveCount(0);

  // ...and its link is the same one, and opens the new version.
  await expect(updatedLink).toHaveAttribute('href', todo.link);
  const after = await openFromStore(page, context, updatedLink, todo.link);
  await expect(after.getByRole('heading', { name: 'After' })).toBeVisible();
  await after.close();

  // A removed app leaves the list after a reload, and its link stops
  // opening: its port is closed.
  expect(await remove(request, todo.slug)).toEqual(updated);

  await page.reload();
  await expect(page.getByRole('link', { name: `Open ${kept.name}`, exact: true })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole('link', { name: `Open ${updated.name}`, exact: true })).toHaveCount(0);
  await expect(request.get(todo.link)).rejects.toThrow();

  // Through all of that, nothing went to another host than the store and
  // the app: not CanvasKit from Google's CDN, not fonts from
  // fonts.gstatic.com.
  const elsewhere = requests.filter((url) => {
    const { protocol } = new URL(url);
    return protocol !== 'data:' && protocol !== 'blob:' && ![origin, appOrigin].includes(new URL(url).origin);
  });
  expect(elsewhere).toEqual([]);
  // The one CanvasKit the store ships, the full one, which the iPhone's
  // Safari loads too (frontend/web/flutter_bootstrap.js).
  const canvaskit = requests.filter((url) => new URL(url).pathname.startsWith('/canvaskit/'));
  expect(canvaskit).toContain(`${origin}/canvaskit/canvaskit.wasm`);
  expect(canvaskit.filter((url) => !/\/canvaskit\/canvaskit\.(js|wasm)$/.test(url))).toEqual([]);
  expect(requests.length).toBeGreaterThan(0);
});
