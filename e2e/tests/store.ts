// Helpers the specs share: the store's address, and deploying and removing
// apps through its GraphQL API.
import { expect, type APIRequestContext } from '@playwright/test';

// The store page's address on the local tailnet, like https://127.0.0.1:41234/
// (see playwright.config.ts).
export function storePage(): string {
  const url = process.env.HUMHIVE_STORE;
  if (!url) throw new Error('HUMHIVE_STORE is not set: did humhive serve start?');
  return url;
}

export type App = { slug: string; name: string; link: string };

// Sends a request to the store's GraphQL API with the X-Humhive header, as
// `humhive mcp` does, and returns its data, failing the test on an error.
async function graphql(request: APIRequestContext, body: { data: object } | { multipart: Record<string, unknown> }) {
  const response = await request.post(new URL('/graphql', storePage()).href, { headers: { 'X-Humhive': '1' }, ...body });
  expect(response.ok(), await response.text()).toBeTruthy();
  const result = await response.json();
  expect(result.errors).toBeUndefined();
  return result.data;
}

// Deploys an app through the GraphQL API, as `humhive mcp` does: a
// multipart upload with the X-Humhive header. Given a slug, it updates that
// app instead of adding one.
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

// Removes every app in the store, so a test starts with an empty one.
export async function removeAll(request: APIRequestContext) {
  const data = await graphql(request, { data: { query: '{ apps { slug } }' } });
  for (const { slug } of data.apps as { slug: string }[]) await remove(request, slug);
}
