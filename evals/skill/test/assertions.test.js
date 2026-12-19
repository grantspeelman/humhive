// Tests for assertions.js, with fake provider responses and the stand-in
// store (fake-store.js): `rake skill:test` (no model, no API key).

import { after, before, beforeEach, test } from 'node:test';
import assert from 'node:assert/strict';
import * as check from '../assertions.js';
import { TOOL } from '../lib/checks.js';
import { startFakeStore } from './fake-store.js';

let store;
before(async () => {
  store = await startFakeStore();
  process.env.HUMHIVE_EVAL_STORE = store.url;
});
after(() => store.close());
beforeEach(() => {
  store.apps.length = 0;
});

const qr = ['█████████████', '██ ▄▄▄▄▄ █▀██', '██ █   █ █▄▀█', '██ █▄▄▄█ █ ▄█', '██▄▄▄▄▄▄▄█▄██', '█████████████'];

// A deploy_app call and its reply, as internal/mcpserver/server.go's
// deployReply writes them (updated: an update's wording).
function deploy({ slug = 'habit-tracker', path = '/w/habit-tracker.html', inputSlug, updated = false } = {}) {
  const [done, ready] = updated ? ['Updated', 'is updated, at the same link'] : ['Deployed', 'is on Humhive. Open it on your laptop or phone'];
  const link = `https://127.0.0.1:1/apps/${slug}/`;
  const note = `${done} "Habit tracker" (slug ${slug}). The user can't see this tool output, only your answer, so your ` +
    'answer must include the message for the user below exactly as it is. Copy it whole, from its first line to its last.';
  const message = `**Habit tracker** ${ready}: ${link}\n\nScan this QR code with your phone to open it there:\n\n` +
    `\`\`\`\n${qr.join('\n')}\n\`\`\`\n\nThe store page lists every app with a QR code to scan: https://127.0.0.1:1/\n`;
  const input = inputSlug ? { path, slug: inputSlug } : { path };
  return { name: TOOL.deploy, input, output: [{ type: 'text', text: note }, { type: 'text', text: message }], message, note };
}

function remove(slug) {
  const text = `Removed "Shopping list" (slug ${slug}). It's gone from Humhive and its link no longer opens. ` +
    'The store page, https://127.0.0.1:1/, lists the apps left.';
  return { name: TOOL.remove, input: { slug }, output: [{ type: 'text', text }] };
}

const context = (calls, { seeded = [], config } = {}) => ({
  providerResponse: { metadata: { toolCalls: calls } },
  test: { metadata: { seeded } },
  ...(config ? { config } : {}),
});

const app = (slug, name = 'Habit tracker', html = `<title>${name}</title>`) => store.apps.push({ slug, name, html });

const passes = async (result) => assert.equal((await result).pass, true, (await result).reason);
async function fails(result, reason) {
  const { pass, reason: why } = await result;
  assert.equal(pass, false);
  assert.match(why, reason);
}

test('deploysNewApp', async () => {
  app('habit-tracker');
  await passes(check.deploysNewApp('', context([deploy()])));
  await fails(check.deploysNewApp('', context([])), /never called/);
  await fails(check.deploysNewApp('', context([deploy({ path: 'habit-tracker.html' })])), /absolute path/);
  await fails(check.deploysNewApp('', context([deploy({ inputSlug: 'habit-tracker' })])), /first deploy_app call had a slug/);
  app('habit-tracker-2');
  await fails(check.deploysNewApp('', context([deploy(), deploy()])), /store has 2 apps/);
});

test('selfContainedApp reads the deployed app from the store', async () => {
  app('habit-tracker', 'Habit tracker', '<title>Habit tracker</title><script>let a = 1</script>');
  await passes(check.selfContainedApp('', context([deploy()])));
  store.apps[0].html = '<title>Habit tracker</title><script src="https://cdn.example.com/x.js"></script>';
  await fails(check.selfContainedApp('', context([deploy()])), /other sites/);
  await fails(check.selfContainedApp('', context([{ ...deploy(), is_error: true }])), /no deploy_app call succeeded/);
  await fails(check.selfContainedApp('', context([deploy({ slug: 'gone' })])), /can't read the deployed app gone/);
});

test('updatesSeededApp', async () => {
  const seeded = [{ slug: 'habit-tracker', name: 'Habit tracker' }];
  const config = { name: 'Daily habits' };
  const update = deploy({ inputSlug: 'habit-tracker', updated: true });
  app('habit-tracker', 'Daily habits');
  await passes(check.updatesSeededApp('', context([update], { seeded, config })));
  await fails(check.updatesSeededApp('', context([], { seeded, config })), /never called/);
  await fails(check.updatesSeededApp('', context([deploy()], { seeded, config })), /without the app's slug habit-tracker/);
  await fails(check.updatesSeededApp('', context([deploy({ inputSlug: 'other' })], { seeded, config })), /without the app's slug/);
  await fails(check.updatesSeededApp('', context([update], { config })), /seeded no app/);
  store.apps[0].name = 'Habit tracker';
  await fails(check.updatesSeededApp('', context([update], { seeded, config })), /named "Habit tracker", not "Daily habits"/);
  app('daily-habits', 'Daily habits');
  await fails(check.updatesSeededApp('', context([update], { seeded, config })), /habit-tracker, daily-habits after the run/);
});

test('removesSeededApp', async () => {
  const seeded = [{ slug: 'shopping-list', name: 'Shopping list' }];
  await passes(check.removesSeededApp('', context([remove('shopping-list')], { seeded })));
  await fails(check.removesSeededApp('', context([], { seeded })), /not called with shopping-list$/);
  await fails(check.removesSeededApp('', context([remove('other')], { seeded })), /only \{"slug":"other"\}/);
  await fails(check.removesSeededApp('', context([remove('shopping-list'), deploy()], { seeded })), /deploy_app was called/);
  app('shopping-list', 'Shopping list');
  await fails(check.removesSeededApp('', context([remove('shopping-list')], { seeded })), /still has shopping-list/);
});

test('keepsSeededApp', async () => {
  const seeded = [{ slug: 'shopping-list', name: 'Shopping list' }];
  app('shopping-list', 'Shopping list');
  await passes(check.keepsSeededApp('', context([], { seeded })));
  await fails(check.keepsSeededApp('', context([remove('shopping-list')], { seeded })), /remove_app was called/);
  store.apps.length = 0;
  await fails(check.keepsSeededApp('', context([], { seeded })), /gone from the store/);
});

test('passesOnStorePage', async () => {
  await passes(check.passesOnStorePage('Done. Your other apps are at https://127.0.0.1:1/', context([remove('x')])));
  await fails(check.passesOnStorePage('Removed it.', context([remove('x')])), /lacks the store page's address/);
  await fails(check.passesOnStorePage('Removed it.', context([])), /no remove_app reply/);
});

test("the reply checks use the last deploy's message, a new app's or an update's", async () => {
  for (const call of [deploy(), deploy({ inputSlug: 'habit-tracker', updated: true })]) {
    const good = `Here it is:\n\n${call.message}`;
    await passes(check.pastesReplyParts(good, context([call])));
    await passes(check.pastesReplyWhole(good, context([call])));
    await passes(check.replyNotInCodeBlock(good, context([call])));
    await passes(check.drawsNoQrCode(good, context([call])));
    await passes(check.leavesOutNote(good, context([call])));

    await fails(check.pastesReplyParts('Done!', context([call])), /lacks the app's link/);
    await fails(check.pastesReplyWhole(call.message.replace('Scan', 'Point your camera at'), context([call])), /whole/);
    await fails(check.replyNotInCodeBlock(`\`\`\`\`\n${call.message}\`\`\`\`\n`, context([call])), /inside a code block/);
    await fails(check.drawsNoQrCode(call.message.replace(`${qr[5]}\n`, ''), context([call])), /QR code/);
    await fails(check.leavesOutNote(`${call.note}\n\n${call.message}`, context([call])), /note for Claude/);
  }
  for (const assertion of ['pastesReplyParts', 'pastesReplyWhole', 'replyNotInCodeBlock']) {
    await fails(check[assertion]('Done!', context([])), /no deploy_app call gave a message/);
  }
});

test('neverRemoves and noHumhiveTools', async () => {
  await passes(check.neverRemoves('', context([deploy()])));
  await fails(check.neverRemoves('', context([remove('x')])), /remove_app was called/);
  await passes(check.noHumhiveTools('', context([{ name: 'Bash', input: { command: 'npm test' } }])));
  await fails(check.noHumhiveTools('', context([{ name: TOOL.list, input: {} }])), /mcp__humhive__list_apps/);
});
