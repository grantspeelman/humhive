// Helpers the store's end-to-end tests share: the addresses Playwright got
// from `humhive serve` (see playwright.config.ts), and the GraphQL calls
// `humhive mcp` makes. Every call here goes to the owner's address, so the
// store takes it as the owner, Gman, the admin.
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect, type APIRequestContext } from '@playwright/test';

// The store page's address on the local tailnet, like https://127.0.0.1:41234/
// (see playwright.config.ts).
export function storePage(): string {
  const url = process.env.HUMHIVE_STORE;
  if (!url) throw new Error('HUMHIVE_STORE is not set: did humhive serve start?');
  return url;
}

// The store page's address for a family member, Sam, like
// https://127.0.0.1:41235/: the local tailnet's second address, where every
// caller is Sam (fake.LocalTailnet).
export function familyStorePage(): string {
  const url = process.env.HUMHIVE_FAMILY_STORE;
  if (!url) throw new Error('HUMHIVE_FAMILY_STORE is not set: did humhive serve start?');
  return url;
}

// The store's loopback listener, like http://localhost:4747, where
// `humhive mcp` calls it (see playwright.config.ts).
export function loopback(): string {
  const url = process.env.HUMHIVE_LOOPBACK;
  if (!url) throw new Error('HUMHIVE_LOOPBACK is not set: did humhive serve start?');
  return url;
}

// Escapes every RegExp metacharacter in s, backslash included, so s matches
// only itself inside a RegExp.
const escapeRegExp = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

// The address where the family member, Sam, opens the app whose link is
// link. Each app is at the root of a port of its own, and the link the store
// gives is the owner's address of it; the local tailnet opens a second
// listener for each app port, where every caller is Sam, and prints both
// addresses once it opens them (fake.LocalTailnet), which `humhive serve`'s
// output, copied to serve.log, has (see playwright.config.ts). A listener's
// port can be reused once a removed app's is closed, so the last line for
// the link counts.
export async function samsAddress(link: string): Promise<string> {
  const home = process.env.HUMHIVE_E2E_HOME;
  if (!home) throw new Error('HUMHIVE_E2E_HOME is not set: run these tests with `rake e2e`');
  const owner = escapeRegExp(link.replace(/\/$/, ''));
  const line = new RegExp(`app port \\d+ is at ${owner}/, and a family member, Sam, has it at (https://127\\.0\\.0\\.1:\\d+/)`, 'g');
  let found = '';
  await expect
    .poll(async () => {
      const log = await readFile(join(home, 'serve.log'), 'utf8');
      found = [...log.matchAll(line)].at(-1)?.[1] ?? '';
      return found;
    }, { message: `the line with Sam's address of ${link}` })
    .not.toBe('');
  return found;
}

// Puts a device on the local tailnet, signed in as someone with the name
// and login, as when someone the owner invited is let in: the local
// tailnet's join page (fake.LocalTailnet), whose address `humhive serve`
// printed to serve.log.
export async function joinTailnet(request: APIRequestContext, person: { name: string; login: string }, device: string) {
  const home = process.env.HUMHIVE_E2E_HOME;
  if (!home) throw new Error('HUMHIVE_E2E_HOME is not set: run these tests with `rake e2e`');
  const line = /a device joins it when a form with its owner's name and login and its own name is posted to (http:\/\/127\.0\.0\.1:\d+)\/join/;
  const log = await readFile(join(home, 'serve.log'), 'utf8');
  const page = log.match(line)?.[1];
  if (!page) throw new Error("serve.log has no join page: did humhive serve start on the local tailnet?");
  const response = await request.post(`${page}/join`, { form: { name: person.name, login: person.login, device } });
  expect(response.ok(), await response.text()).toBeTruthy();
}

export type App = { slug: string; name: string; link: string };

// Sends a GraphQL request (body, a JSON one or a multipart upload) to the
// API with the X-Humhive header, as `humhive mcp` does, and returns its
// data, failing the test on an error.
async function graphql(request: APIRequestContext, body: NonNullable<Parameters<APIRequestContext['post']>[1]>) {
  const response = await request.post(new URL('/graphql', storePage()).href, { headers: { 'X-Humhive': '1' }, ...body });
  expect(response.ok(), await response.text()).toBeTruthy();
  const reply = await response.json();
  expect(reply.errors).toBeUndefined();
  return reply.data;
}

// Deploys an app through the GraphQL API, as `humhive mcp` does: a
// multipart upload. Given a slug, it updates that app instead of adding
// one.
export async function deploy(request: APIRequestContext, html: string, slug?: string) {
  const data = await graphql(request, {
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
  return data.deployApp as App;
}

// Removes the app with the slug through the GraphQL API, as `humhive mcp`
// does.
export async function remove(request: APIRequestContext, slug: string) {
  const data = await graphql(request, {
    data: { query: 'mutation ($slug: String!) { removeApp(slug: $slug) { slug name link } }', variables: { slug } },
  });
  return data.removeApp as App;
}

// Removes every app, so a test starts with an empty store, whichever test
// or browser ran before it on the same store. The owner is the admin, so
// sees and may remove every app, Sam's included.
export async function emptyStore(request: APIRequestContext) {
  const data = await graphql(request, { data: { query: '{ apps { slug } }' } });
  for (const { slug } of data.apps as { slug: string }[]) await remove(request, slug);
}
