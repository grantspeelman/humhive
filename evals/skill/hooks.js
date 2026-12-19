// promptfoo's beforeEach hook (promptfooconfig.yaml, extensions): before
// each run of a test (every test, for every model and arm), it empties the
// throwaway store and deploys the apps the test's metadata.seed names
// (files relative to this directory), so no run sees another's apps. The
// runs share the store, so they run one at a time (rake skill:eval passes
// -j 1). The seeded apps go into the test's metadata.seeded, for the
// assertions.

import { readFile } from 'node:fs/promises';
import { deployApp, resetStore, storeURL } from './lib/store.js';

export async function beforeEach({ test }) {
  const store = storeURL();
  await resetStore(store);
  const seeded = [];
  for (const file of test.metadata?.seed ?? []) {
    seeded.push(await deployApp(store, await readFile(new URL(file, import.meta.url))));
  }
  return { test: { ...test, metadata: { ...test.metadata, seeded } } };
}
