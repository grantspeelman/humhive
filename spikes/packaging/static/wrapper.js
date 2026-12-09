// The wrapper's script: registers the wrapper's service worker and runs the
// backup bridge, following the rules in docs/spikes/packaging.md. Every
// message it receives, and what it did with it, goes to /__snug/log.
//
// Two ways to save, as the plan tests them (chosen by the page's query,
// backup=direct, the default, or backup=fallback):
//   (i)  direct: the wrapper saves on the message, with an <a download>
//        blob link;
//   (ii) fallback: the wrapper keeps the checked backup and shows its own
//        "Save backup" button; a tap on it saves once, through the share
//        sheet if the browser can share files, otherwise the same blob link.
'use strict';

const MAX_BACKUP_BYTES = 5 * 1024 * 1024; // 5 MiB of UTF-8, decided 9 Dec 2026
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
const mode = new URLSearchParams(location.search).get('backup') === 'fallback' ? 'fallback' : 'direct';
let lastSaveAt = -Infinity;
let pending = null; // fallback: the checked backup waiting for a tap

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
  // A UTF-8 encoding is never shorter than the string's UTF-16 length, so
  // a string longer than the limit is over it without encoding it.
  // The two checks log different reasons, so a run can tell which one
  // refused a message.
  if (msg.json.length > MAX_BACKUP_BYTES) return 'over the size limit (length)';
  if (new Blob([msg.json]).size > MAX_BACKUP_BYTES) return 'over the size limit (UTF-8)';
  try { JSON.parse(msg.json); } catch (e) { return 'not JSON'; }
  if (!navigator.userActivation || !navigator.userActivation.isActive) return 'no user activation';
  // In the fallback the limit is one save per tap on the wrapper's button,
  // so a later message only replaces the pending backup.
  if (mode === 'direct' && performance.now() - lastSaveAt < ACTIVATION_WINDOW_MS) return 'already saved for this activation';
  return '';
}

// The wrapper chooses the name, extension and type; the app chooses none.
// appName is the app's host label (lower-case letters, digits, hyphens).
// The date is the user's local date (decided 9 Dec 2026), not UTC.
function backupName() {
  const d = new Date();
  const pad = (n) => String(n).padStart(2, '0');
  return appName + '-backup-' + d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()) + '.json';
}

function download(json) {
  const name = backupName();
  const blob = new Blob([json], { type: 'application/json' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 10000);
  return { name, type: blob.type, method: 'download' };
}

function save(json) {
  lastSaveAt = performance.now();
  return download(json);
}

// Fallback: the wrapper's own bar, outside the app frame.
let bar = null;
function showSaveButton() {
  if (bar) { bar.hidden = false; return; }
  bar = document.createElement('div');
  bar.id = 'snug-backup';
  const text = document.createElement('p');
  text.textContent = 'Your backup file isn\'t protected; keep it somewhere private.';
  const button = document.createElement('button');
  button.id = 'snug-save';
  button.type = 'button';
  button.textContent = 'Save backup';
  button.addEventListener('click', onSaveTap);
  bar.append(text, button);
  body.append(bar);
}

async function onSaveTap() {
  if (!pending) return;
  const json = pending;
  pending = null; // one save per tap
  bar.hidden = true;
  const entry = { event: 'fallback-tap', activation: !!(navigator.userActivation && navigator.userActivation.isActive) };
  const file = new File([json], backupName(), { type: 'application/json' });
  if (navigator.canShare && navigator.canShare({ files: [file] })) {
    try {
      await navigator.share({ files: [file] });
      log(Object.assign(entry, { method: 'share', savedAs: file.name, savedType: file.type }));
    } catch (e) {
      log(Object.assign(entry, { method: 'share', error: String(e) }));
    }
    return;
  }
  const saved = download(json);
  log(Object.assign(entry, { method: saved.method, savedAs: saved.name, savedType: saved.type,
    shareFiles: !!navigator.canShare, share: 'share' in navigator }));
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
  if (mode === 'fallback') {
    pending = event.data.json;
    showSaveButton();
    log(Object.assign(entry, { accepted: true, mode, offered: 'Save backup button' }));
    return;
  }
  const saved = save(event.data.json);
  log(Object.assign(entry, { accepted: true, mode, savedAs: saved.name, savedType: saved.type, method: saved.method }));
});
