// A stand-in for the store's HTTP API, for the tests of lib/store.js,
// hooks.js and assertions.js: just enough GraphQL (exactly the operations
// lib/store.js sends, which test/schema.test.js checks against the real
// schema) and app pages, on a free local port. Like the real store, it wants X-Humhive: 1 on GraphQL requests,
// names an app after its <title> and gives a new app a slug from its name,
// with -2, -3 and so on when another has it.

import http from 'node:http';
import { title } from '../lib/checks.js';
import { OPERATIONS } from '../lib/store.js';

const slugOf = (name) => name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');

// Starts the stand-in; returns { url, apps, requests, close }. apps is its
// list of { slug, name, html }, for a test to set up and look at.
export async function startFakeStore() {
  const apps = [];
  const requests = [];
  const server = http.createServer(async (req, res) => {
    const body = Buffer.concat(await Array.fromAsync(req)).toString();
    requests.push({ method: req.method, url: req.url, humhive: req.headers['x-humhive'] });
    const send = (status, data, type = 'application/json') => {
      res.writeHead(status, { 'Content-Type': type });
      res.end(type === 'application/json' ? JSON.stringify(data) : data);
    };
    const page = req.url.match(/^\/apps\/([^/]+)\/$/);
    if (req.method === 'GET' && page) {
      const app = apps.find((a) => a.slug === decodeURIComponent(page[1]));
      return app ? send(200, app.html, 'text/html') : send(404, 'not found', 'text/plain');
    }
    if (req.method !== 'POST' || req.url !== '/graphql') return send(404, 'not found', 'text/plain');
    if (req.headers['x-humhive'] !== '1') return send(403, { errors: [{ message: 'missing X-Humhive header' }] });
    const errors = (message) => send(200, { errors: [{ message }] });
    const view = ({ slug, name }) => ({ slug, name, link: `https://127.0.0.1:1/apps/${slug}/` });

    if (req.headers['content-type']?.startsWith('multipart/form-data')) {
      const form = await new Request('http://x/', { method: 'POST', headers: req.headers, body }).formData();
      if (JSON.parse(form.get('operations')).query !== OPERATIONS.deployApp) return errors('unknown query');
      const html = await form.get('0').text();
      const name = title(html);
      if (!name) return errors('the HTML has no <title>');
      let slug = slugOf(name);
      for (let n = 2; apps.some((a) => a.slug === slug); n++) slug = `${slugOf(name)}-${n}`;
      const app = { slug, name, html };
      apps.push(app);
      return send(200, { data: { deployApp: view(app) } });
    }
    const { query, variables } = JSON.parse(body);
    if (query === OPERATIONS.removeApp) {
      const at = apps.findIndex((a) => a.slug === variables.slug);
      if (at < 0) return errors('no app with that slug');
      const [app] = apps.splice(at, 1);
      return send(200, { data: { removeApp: view(app) } });
    }
    if (query === OPERATIONS.apps) return send(200, { data: { apps: apps.map(view) } });
    return errors('unknown query');
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const url = `http://127.0.0.1:${server.address().port}`;
  return { url, apps, requests, close: () => new Promise((resolve) => server.close(resolve)) };
}
