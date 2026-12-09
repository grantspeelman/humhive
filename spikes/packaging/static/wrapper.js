// The wrapper's script: registers the wrapper's service worker and runs the
// backup bridge, following the rules in docs/spikes/packaging.md. Every
// message it receives, and what it did with it, goes to /__snug/log.
'use strict';

const MAX_BACKUP_BYTES = 1024 * 1024;
// One save per user activation, approximated: Chrome keeps a tap's
// activation for about 5 seconds and the wrapper cannot see when the tap
// happened, so it allows one save per 5-second window, only while the
// activation is active. Cost: a genuine second tap within 5 seconds is
// refused, and it relies on Chromium's constant. The wrapper's own "Save
// backup" button (the fallback) is the exact form.
const ACTIVATION_WINDOW_MS = 5000;

const body = document.body;
const appName = body.dataset.app;
const setup = body.dataset.setup;
const frameOrigin = body.dataset.frameOrigin;
const frame = document.getElementById('app');
let lastSaveAt = -Infinity;

function log(entry) {
  fetch('/__snug/log', { method: 'POST', body: JSON.stringify(entry), keepalive: true }).catch(() => {});
}

if ('serviceWorker' in navigator) {
  // With the page's query, so the worker precaches this exact wrapper URL
  // (see precacheList in apps.go).
  navigator.serviceWorker.register('/sw.js' + location.search, { scope: '/' }).then(
    (reg) => log({ event: 'sw-registered', scope: reg.scope }),
    (err) => log({ event: 'sw-failed', error: String(err) }));
}

function preview(data) {
  let s;
  try { s = typeof data === 'string' ? data : JSON.stringify(data); } catch (e) { s = String(data); }
  return s && s.length > 300 ? s.slice(0, 300) + '...' : s;
}

// check returns the reason to reject a message, or '' to accept it.
function check(event) {
  if (event.source !== frame.contentWindow) return 'source is not the app frame';
  const expectedOrigin = setup === 'a' ? 'null' : frameOrigin;
  if (event.origin !== expectedOrigin) return 'origin ' + event.origin + ' is not ' + expectedOrigin;
  const msg = event.data;
  if (!msg || typeof msg !== 'object' || msg.type !== 'snugcubby:backup') return 'not a backup message';
  if (typeof msg.json !== 'string') return 'json is not a string';
  if (new Blob([msg.json]).size > MAX_BACKUP_BYTES) return 'over the size limit';
  try { JSON.parse(msg.json); } catch (e) { return 'not JSON'; }
  if (!navigator.userActivation || !navigator.userActivation.isActive) return 'no user activation';
  if (performance.now() - lastSaveAt < ACTIVATION_WINDOW_MS) return 'already saved for this activation';
  return '';
}

function save(json) {
  lastSaveAt = performance.now();
  // The wrapper chooses the name, extension and type; the app chooses none.
  const name = appName + '-backup-' + new Date().toISOString().slice(0, 10) + '.json';
  const blob = new Blob([json], { type: 'application/json' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 10000);
  return { name, type: blob.type };
}

window.addEventListener('message', (event) => {
  const reason = check(event);
  const entry = {
    event: 'message',
    fromFrame: event.source === frame.contentWindow,
    origin: event.origin,
    data: preview(event.data),
    activation: !!(navigator.userActivation && navigator.userActivation.isActive),
  };
  if (reason) {
    log(Object.assign(entry, { accepted: false, reason }));
    return;
  }
  const saved = save(event.data.json);
  log(Object.assign(entry, { accepted: true, savedAs: saved.name, savedType: saved.type }));
});
