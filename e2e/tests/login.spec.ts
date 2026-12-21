import { test, expect } from '@playwright/test';

// The first start: the store waits for the owner to log in to Tailscale
// (D39). This store is the e2e build's second one (playwright.config.ts),
// which shows a fake login page's address as the login link and joins its
// local tailnet once that page has been opened (D40). Until it has joined,
// the store page is only on its localhost address.
function loginStore(): string {
  const url = process.env.HUMHIVE_LOGIN_STORE;
  if (!url) throw new Error('HUMHIVE_LOGIN_STORE is not set: did the login humhive serve start?');
  return url;
}

test('before the login the store page shows the Tailscale login link, and logging in clears it', async ({ page, context, request }) => {
  const store = loginStore();
  // An app deployed before the login, which has no link until the store
  // joins.
  const deployed = await request.post(`${store}/graphql`, {
    headers: { 'X-Humhive': '1' },
    multipart: {
      operations: JSON.stringify({
        query: 'mutation ($file: Upload!) { deployApp(file: $file) { slug name link } }',
        variables: { file: null },
      }),
      map: JSON.stringify({ file: ['variables.file'] }),
      file: { name: 'app.html', mimeType: 'text/html', buffer: Buffer.from('<!doctype html><title>Notes</title>') },
    },
  });
  expect(deployed.ok(), await deployed.text()).toBeTruthy();
  const app = (await deployed.json()).data.deployApp;
  expect(app.link).toBeNull();

  await page.goto(`${store}/`);

  const login = page.getByRole('link', { name: 'Log in to Tailscale', exact: true });
  await expect(login).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText('Put Humhive on your tailnet')).toBeVisible();
  const href = await login.getAttribute('href');
  expect(href).toMatch(/^http:\/\/127\.0\.0\.1:\d+\/login$/);
  await expect(page.getByText("No link yet: Humhive hasn't joined your tailnet.")).toBeVisible();
  // On the store's laptop (its localhost address) you're the admin, who has
  // no Tailscale login until the store joins.
  await expect(page.getByText("You're the laptop's owner", { exact: true })).toBeVisible();
  // Marks this load of the page, to tell later that it never reloaded.
  await page.evaluate(() => ((window as unknown as { humhiveLoad: string }).humhiveLoad = 'before the login'));

  // Opening the link logs in: it opens in a new tab, and the store joins.
  const opened = context.waitForEvent('page');
  await login.click();
  const loginPage = await opened;
  await expect(loginPage).toHaveURL(href!);
  await expect(loginPage.getByRole('heading', { name: 'Logged in to the local test tailnet' })).toBeVisible();

  // The page asks the store again by itself: the banner goes, and the app
  // gets its link on the local tailnet, the root of a port of its own,
  // without a reload.
  await expect(login).toHaveCount(0, { timeout: 15_000 });
  await expect(page.getByText('Put Humhive on your tailnet')).toHaveCount(0);
  // The store joined as the local tailnet's owner, Gman, its admin now.
  await expect(page.getByText('Signed in as Gman', { exact: true })).toBeVisible();
  const appLink = page.getByRole('link', { name: `Open ${app.name}`, exact: true });
  await expect(appLink).toBeVisible();
  await expect(appLink).toHaveAttribute('href', /^https:\/\/127\.0\.0\.1:\d+\/$/);
  expect(await page.evaluate(() => (window as unknown as { humhiveLoad?: string }).humhiveLoad)).toBe('before the login');
  expect(page.url()).toBe(`${store}/`);
});
