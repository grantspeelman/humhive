// Injected into the app document in setup (b): registers the frame
// origin's own service worker, because the wrapper's cannot control a
// cross-origin frame. The document's query goes with it, so the worker
// precaches the document as this frame was opened (see precacheList in
// apps.go).
'use strict';
if ('serviceWorker' in navigator) {
  navigator.serviceWorker.register('/app-sw.js' + location.search, { scope: '/' }).catch((err) => console.warn('app service worker:', err));
}
