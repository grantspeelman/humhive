// The wrapper's service worker. Network first, falling back to the cache,
// so a page always gets the current wrapper while online and the last one
// offline. It only handles its own origin's GET requests.
//
// The server fills in PRECACHE (see precacheList in apps.go): what it
// caches at install, so the wrapper opens offline after one online visit.
// wrapper.js registers it with the wrapper page's own query, so the list
// names the exact wrapper URL that was opened (and the manifest's
// start_url).
'use strict';

const CACHE = 'wrapper-v1';
const PRECACHE = __PRECACHE__;
const NETWORK_TIMEOUT_MS = __NETWORK_TIMEOUT_MS__;

self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(CACHE).then((c) => c.addAll(PRECACHE)).then(() => self.skipWaiting()));
});

self.addEventListener('activate', (event) => {
  event.waitUntil(self.clients.claim());
});

// network fetches req and caches a good answer: a 200-range response
// other than 206 (a partial body must not stand in for the whole file).
// A failed answer (a 502 from a proxy, say) is replaced by the cached copy
// if there is one. A fetch that fails outright falls back to the cache.
// Cache lookups are by exact URL: each page registers its worker with its
// own query, so the precached URLs are exactly the ones it requests.
//
// With NETWORK_TIMEOUT_MS set (query sw-timeout=<ms>, a variant tried in
// Q3), a cached copy is used if the network has not answered by then, so a
// host that does not answer at all (asleep) does not hold the page up; the
// fetch carries on and still refreshes the cache. Without it, the cache is
// used only when the fetch fails or answers with an error.
function network(req) {
  const fetched = fetch(req).then((resp) => {
    if (resp.ok && resp.status !== 206) {
      const copy = resp.clone();
      caches.open(CACHE).then((c) => c.put(req, copy));
      return resp;
    }
    return caches.match(req).then((c) => c || resp);
  });
  if (!NETWORK_TIMEOUT_MS) return fetched.catch(() => caches.match(req));
  return new Promise((resolve) => {
    let done = false;
    const finish = (r) => { if (!done) { done = true; resolve(r); } };
    const timer = setTimeout(() => caches.match(req).then((c) => { if (c) finish(c); }), NETWORK_TIMEOUT_MS);
    fetched.then((r) => { clearTimeout(timer); finish(r); },
      () => { clearTimeout(timer); caches.match(req).then(finish); });
  });
}

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET' || new URL(req.url).origin !== self.location.origin) return;
  event.respondWith(network(req));
});
