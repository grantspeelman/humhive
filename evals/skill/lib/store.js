// A small client of the throwaway store's GraphQL API (and its app pages),
// the one `rake skill:eval` starts (its address is in HUMHIVE_EVAL_STORE), for the hooks
// that reset and seed it before each run (hooks.js) and the assertions that
// look at it after (assertions.js). It speaks the API as `humhive mcp` does
// (internal/storeclient): every request carries X-Humhive: 1, and files go
// up with the GraphQL multipart request spec.

export function storeURL(env = process.env) {
  const url = env.HUMHIVE_EVAL_STORE;
  if (!url) throw new Error('HUMHIVE_EVAL_STORE is not set: run the evals with `rake skill:eval`');
  return url.replace(/\/+$/, '');
}

async function graphql(store, body, headers = {}) {
  const response = await fetch(`${store}/graphql`, { method: 'POST', headers: { 'X-Humhive': '1', ...headers }, body });
  const answer = await response.json().catch(() => null);
  if (!answer || answer.errors?.length) {
    const said = answer?.errors?.map((error) => error.message).join('; ') ?? `HTTP ${response.status}`;
    throw new Error(`the store at ${store} said: ${said}`);
  }
  return answer.data;
}

const json = { 'Content-Type': 'application/json' };

// The GraphQL operations it sends; test/schema.test.js checks them against
// the schema (schema.graphql at the repository's root).
export const OPERATIONS = {
  apps: '{ apps { slug name link } }',
  removeApp: 'mutation($slug: String!) { removeApp(slug: $slug) { slug } }',
  deployApp: 'mutation($file: Upload!) { deployApp(file: $file) { slug name link } }',
};

// Every app in the store, oldest first: { slug, name, link }.
export async function apps(store) {
  return (await graphql(store, JSON.stringify({ query: OPERATIONS.apps }), json)).apps;
}

export async function removeApp(store, slug) {
  await graphql(store, JSON.stringify({ query: OPERATIONS.removeApp, variables: { slug } }), json);
}

// Adds a new app from html; returns it, { slug, name, link }.
export async function deployApp(store, html) {
  const form = new FormData();
  form.append('operations', JSON.stringify({ query: OPERATIONS.deployApp, variables: { file: null } }));
  form.append('map', JSON.stringify({ 0: ['variables.file'] }));
  form.append('0', new Blob([html], { type: 'text/html' }), 'app.html');
  return (await graphql(store, form)).deployApp;
}

// The HTML the store serves for the app with the slug: what was deployed,
// with the store's home screen tags (relative links) added.
export async function appHTML(store, slug) {
  const response = await fetch(`${store}/apps/${encodeURIComponent(slug)}/`);
  if (!response.ok) throw new Error(`the store at ${store} has no app ${slug} (HTTP ${response.status})`);
  return response.text();
}

// Removes every app, so each run starts from an empty store.
export async function resetStore(store) {
  for (const app of await apps(store)) await removeApp(store, app.slug);
}
