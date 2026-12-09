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

// fromCache prefers the exact URL, then the same path with any query: the
// query selects the spike's setup, so an exact match is the right copy.
function fromCache(req) {
  return caches.match(req).then((r) => r || caches.match(req, { ignoreSearch: true }));
}

// network fetches req and caches a good answer. With NETWORK_TIMEOUT_MS
// set (query sw-timeout=<ms>, a variant tried in Q3), a cached copy is
// used if the network has not answered by then, so a host that does not
// answer at all (asleep) does not hold the page up; the fetch carries on
// and still refreshes the cache. Without it, the cache is used only when
// the fetch fails.
function network(req) {
  const fetched = fetch(req).then((resp) => {
    if (resp.ok) {
      const copy = resp.clone();
      caches.open(CACHE).then((c) => c.put(req, copy));
    }
    return resp;
  });
  if (!NETWORK_TIMEOUT_MS) return fetched.catch(() => fromCache(req));
  return new Promise((resolve) => {
    let done = false;
    const finish = (r) => { if (!done) { done = true; resolve(r); } };
    const timer = setTimeout(() => fromCache(req).then((c) => { if (c) finish(c); }), NETWORK_TIMEOUT_MS);
    fetched.then((r) => { clearTimeout(timer); finish(r); },
      () => { clearTimeout(timer); fromCache(req).then(finish); });
  });
}

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET' || new URL(req.url).origin !== self.location.origin) return;
  event.respondWith(network(req));
});
