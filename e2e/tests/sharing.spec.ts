import { test, expect, type Browser, type Page, type TestInfo } from '@playwright/test';
import { deploy, emptyStore, familyStorePage, storePage } from './store';

// Two people on one store (the family plan's S3): the owner, Gman, the
// admin, on the local tailnet's address, and a family member, Sam, on its
// second address (fake.LocalTailnet), each in a browser of their own. A new
// app is Just me; Gman shares it with the switch on the store page, and
// then Sam can open it and sees it listed as Gman's.

test.beforeEach(async ({ request }) => emptyStore(request));

// A page in a browser context of Sam's own, sharing nothing with Gman's, on
// the same device as the test's project (a context made by hand doesn't
// get the config's options by itself).
async function samsPage(browser: Browser, testInfo: TestInfo): Promise<Page> {
  const { viewport, userAgent, deviceScaleFactor, isMobile, hasTouch } = testInfo.project.use;
  const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport, userAgent, deviceScaleFactor, isMobile, hasTouch });
  return context.newPage();
}

test('a Just me app is closed to the family until its owner shares it', async ({ page: gman, browser, request }, testInfo) => {
  // Two store pages load, each can take a while in a slow browser, and
  // each loads again after the switch.
  test.setTimeout(120_000);
  const name = `Chores ${testInfo.project.name}`;
  const chores = await deploy(request, `<!doctype html><title>${name}</title><h1>Chores</h1>`);
  // Sam opens the app at its path on Sam's own address: the link the store
  // gives leads to Gman's.
  const forSam = new URL(`/apps/${chores.slug}/`, familyStorePage()).href;

  const sam = await samsPage(browser, testInfo);

  // A new app is Just me: Sam gets the plain refusal, which names no one...
  const refused = await sam.goto(forSam);
  expect(refused?.status()).toBe(403);
  await expect(sam.locator('body')).toContainText('not shared with you');
  await expect(sam.locator('body')).not.toContainText('Gman');

  // ...and doesn't see it on Sam's store page.
  await sam.goto(familyStorePage());
  await expect(sam.getByText('Signed in as Sam', { exact: true })).toBeVisible({ timeout: 30_000 });
  await expect(sam.getByText(/No apps yet/)).toBeVisible({ timeout: 30_000 });
  await expect(sam.getByText(name, { exact: false })).toHaveCount(0);

  // Gman, who owns it, flips its switch to share it with the family.
  await gman.goto(storePage());
  await expect(gman.getByText('Signed in as Gman', { exact: true })).toBeVisible({ timeout: 30_000 });
  await expect(gman.getByRole('link', { name: `Open ${name}`, exact: true })).toBeVisible({ timeout: 30_000 });
  const share = gman.getByRole('switch', { name: /Share with the family/ });
  await expect(share).not.toBeChecked();
  await share.click();
  await expect(share).toBeChecked({ timeout: 30_000 });
  // The switch's label says who can open it now.
  await expect(share).toHaveAccessibleName(/Family: everyone on the tailnet can open it\./);

  // Now Sam opens it...
  const opened = await sam.goto(forSam);
  expect(opened?.status()).toBe(200);
  await expect(sam.getByRole('heading', { name: 'Chores' })).toBeVisible();

  // ...and sees it on Sam's store page as Gman's, with no switch: it isn't
  // Sam's to change.
  await sam.goto(familyStorePage());
  await expect(sam.getByText(`${name}, by Gman`, { exact: true })).toBeVisible({ timeout: 30_000 });
  await expect(sam.getByRole('switch')).toHaveCount(0);

  await sam.context().close();
});
