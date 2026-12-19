// Tests for lib/store.js and hooks.js, against the stand-in store
// (fake-store.js): `rake skill:test` (no model, no API key).

import { after, before, beforeEach as each, test } from 'node:test';
import assert from 'node:assert/strict';
import { beforeEach } from '../hooks.js';
import { appHTML, apps, deployApp, removeApp, resetStore, storeURL } from '../lib/store.js';
import { startFakeStore } from './fake-store.js';

let store;
before(async () => {
  store = await startFakeStore();
  process.env.HUMHIVE_EVAL_STORE = `${store.url}/`;
});
after(() => store.close());
each(() => {
  store.apps.length = 0;
  store.requests.length = 0;
});

test('storeURL reads HUMHIVE_EVAL_STORE, without a trailing slash, and says how to set it', () => {
  assert.equal(storeURL({ HUMHIVE_EVAL_STORE: 'http://localhost:4747//' }), 'http://localhost:4747');
  assert.throws(() => storeURL({}), /rake skill:eval/);
});

test('deploys, lists, reads and removes apps, with the X-Humhive header', async () => {
  const url = storeURL();
  const app = await deployApp(url, '<title>Habit tracker</title><p>hi</p>');
  assert.deepEqual(app, { slug: 'habit-tracker', name: 'Habit tracker', link: 'https://127.0.0.1:1/apps/habit-tracker/' });
  assert.deepEqual((await apps(url)).map((a) => a.slug), ['habit-tracker']);
  assert.equal(await appHTML(url, 'habit-tracker'), '<title>Habit tracker</title><p>hi</p>');
  await removeApp(url, 'habit-tracker');
  assert.deepEqual(await apps(url), []);
  assert.ok(store.requests.filter((r) => r.method === 'POST').every((r) => r.humhive === '1'));
});

test("says what the store said when it refuses, and when an app isn't there", async () => {
  const url = storeURL();
  await assert.rejects(removeApp(url, 'nope'), /said: no app with that slug/);
  await assert.rejects(deployApp(url, '<p>no title</p>'), /said: the HTML has no <title>/);
  await assert.rejects(appHTML(url, 'nope'), /has no app nope \(HTTP 404\)/);
  await assert.rejects(apps('http://127.0.0.1:1'), /fetch failed|ECONNREFUSED/);
});

test('resetStore removes every app', async () => {
  const url = storeURL();
  await deployApp(url, '<title>A</title>');
  await deployApp(url, '<title>B</title>');
  await resetStore(url);
  assert.deepEqual(await apps(url), []);
});

test("the beforeEach hook empties the store, seeds the test's apps and records them", async () => {
  await deployApp(storeURL(), '<title>Left over</title>');
  const test = { vars: { task: 'x' }, metadata: { seed: ['fixtures/seed/shopping-list.html'], other: 1 } };

  const { test: seededTest } = await beforeEach({ test });

  assert.deepEqual(store.apps.map((a) => a.slug), ['shopping-list']);
  assert.deepEqual(seededTest.metadata.seeded, [
    { slug: 'shopping-list', name: 'Shopping list', link: 'https://127.0.0.1:1/apps/shopping-list/' },
  ]);
  assert.equal(seededTest.metadata.other, 1);
  assert.equal(test.metadata.seeded, undefined, "the hook doesn't change the test it's given");
});

test('the beforeEach hook leaves the store empty for a test with nothing to seed', async () => {
  await deployApp(storeURL(), '<title>Left over</title>');
  const { test } = await beforeEach({ test: { vars: {} } });
  assert.deepEqual(store.apps, []);
  assert.deepEqual(test.metadata.seeded, []);
});
