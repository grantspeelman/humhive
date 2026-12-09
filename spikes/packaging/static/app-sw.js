// The app frame's service worker in setup (b), registered by
// app-sw-register.js. Network first, falling back to the cache, so the
// frame gets the current app document online and the last one offline.
// It only handles its own origin's GET requests.
//
// The server fills in PRECACHE (see precacheList in apps.go): the app
// document, with the query the frame was opened with, and its vendored
// libraries. The worker registers during the first load, after the
// libraries have loaded without it, so they are cached here at install
// rather than on a later fetch.
'use strict';

const CACHE = 'app-v1';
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
