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

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET' || new URL(req.url).origin !== self.location.origin) return;
  event.respondWith(
    fetch(req).then((resp) => {
      if (resp.ok) {
        const copy = resp.clone();
        caches.open(CACHE).then((c) => c.put(req, copy));
      }
      return resp;
    }).catch(() => fromCache(req)));
});
