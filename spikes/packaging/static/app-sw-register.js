// Injected into the app document in setup (b): registers the frame
// origin's own service worker, because the wrapper's cannot control a
// cross-origin frame.
'use strict';
if ('serviceWorker' in navigator) {
  navigator.serviceWorker.register('/app-sw.js', { scope: '/' }).catch((err) => console.warn('app service worker:', err));
}
