import { test, expect } from '@playwright/test';
import { familyStorePage, joinTailnet, storePage } from './store';

// The admin's "Let someone in" walkthrough (the family plan's S8), on the
// local tailnet, where HTTPS is on: inviting on Tailscale's Users page, what
// the family member does, then waiting for their phone to join, with a way
// to start over. A device joins through the local tailnet's join page
// (fake.LocalTailnet); the walkthrough then names who joined, as plain text,
// and shows the store page's QR code.

const usersPage = 'https://login.tailscale.com/admin/users';

test('the admin lets someone in, step by step, and sees who joined', async ({ page, request }, testInfo) => {
  // The store page loads, then the walkthrough asks every few seconds.
  test.setTimeout(120_000);
  // Each browser's joiner has a name of its own, with markup in it, which
  // the page shows as it is.
  const name = `<b>Kim</b> ${testInfo.project.name}`;

  await page.goto(storePage());
  await expect(page.getByText('Signed in as Gman', { exact: true })).toBeVisible({ timeout: 30_000 });
  await page.getByRole('button', { name: 'Let someone in' }).click();

  // HTTPS is on, so it starts at the invite, on Tailscale's Users page.
  const invite = page.getByText('Invite them', { exact: true });
  await expect(invite).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText(/turn on HTTPS/)).toHaveCount(0);
  const users = page.getByRole('link', { name: "Open Tailscale's Users page", exact: true });
  await expect(users).toHaveAttribute('href', usersPage);
  await expect(page.getByText('2. Leave the role as Member.', { exact: true })).toBeVisible();
  const next = page.getByRole('button', { name: 'Next', exact: true });
  await next.click();

  await expect(page.getByText('What they do', { exact: true })).toBeVisible();
  await next.click();

  const waiting = page.getByText('Waiting for them to join\u2026', { exact: true });
  await expect(waiting).toBeVisible();
  await expect(users).toHaveAttribute('href', usersPage);

  // Starting over goes back to the invite.
  await page.getByRole('button', { name: 'Start over', exact: true }).click();
  await expect(invite).toBeVisible({ timeout: 30_000 });
  await next.click();
  await next.click();
  await expect(waiting).toBeVisible();

  // Their phone joins: the page notices on its next ask.
  await joinTailnet(request, { name, login: `kim-${testInfo.project.name}@example.com` }, 'Pixel 10a');

  await expect(page.getByText(`${name} has joined on Pixel 10a`, { exact: true })).toBeVisible({ timeout: 30_000 });
  await expect(page.locator('b')).toHaveCount(0);
  // The QR code's label, for screen readers: the code itself is painted.
  await expect(page.getByText('QR code for the store page', { exact: true })).toBeVisible();
  await expect(page.getByText(storePage(), { exact: true })).toBeVisible();
  await expect(users).toHaveAttribute('href', usersPage);
});

test("a family member doesn't get the walkthrough", async ({ page }) => {
  test.setTimeout(60_000);

  await page.goto(familyStorePage());

  await expect(page.getByText('Signed in as Sam', { exact: true })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole('button', { name: 'Let someone in' })).toHaveCount(0);
});
