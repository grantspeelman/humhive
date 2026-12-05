// The wrapper's service worker. Network first, falling back to the cache,
// so a page always gets the current wrapper while online and the last one
// offline. It only handles its own origin's GET requests.
'use strict';

const CACHE = 'wrapper-v1';
const PRECACHE = ['/', '/__snug/wrapper.js', '/__snug/wrapper.css', '/manifest.webmanifest',
  '/__snug/icon-192.png', '/__snug/icon-512.png'];

self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(CACHE).then((c) => c.addAll(PRECACHE)).then(() => self.skipWaiting()));
});

self.addEventListener('activate', (event) => {
  event.waitUntil(self.clients.claim());
});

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
    }).catch(() => caches.match(req, { ignoreSearch: true })));
});
