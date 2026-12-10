#!/usr/bin/env node
// The packaging spike's backup save, in Chromium: the wrapper-mediated JSON
// backup (docs/spikes/packaging.md, the wrapper's backup rules). Serves the
// purpose-built test app testdata/backup-test/backup-notes.html in the
// chosen configuration ((b), allow-forms allow-modals, hash-based
// script-src) and checks:
//   - the direct save and the fallback (the wrapper's own button), with the
//     saved file's name, bytes and type;
//   - backup messages that break each wrapper rule;
//   - that the app frame cannot download by itself, several ways;
//   - restore from a file picker in the app, as the plan has it.
//
// Usage (as root, from spikes/packaging):
//   node scripts/backup.js [--cases direct-save,frame-a-download-blob,...]
// Writes results/backup-<time>/results.md, results.json and the logs.
'use strict';

const fs = require('fs');
const path = require('path');
const h = require('./harness');

const APP = 'backup-notes';
const TOKENS = ['forms', 'modals'];
const BASE_PARAMS = { csp: 'hash' };
const LIMIT = 5 * 1024 * 1024; // MAX_BACKUP_BYTES in static/wrapper.js
// A time zone whose date differs from UTC's, so the file name shows which
// date the wrapper used. Set for the whole browser context, once, at start.
// UTC+14 (Pacific/Kiritimati) differs from UTC's date from 10:00 to 24:00
// UTC; UTC-12 (Etc/GMT+12) from 00:00 to 12:00 UTC. The edges:
//   - 11:00: the split. A run started on either side keeps at least an
//     hour's margin there (Kiritimati is good from 10:00, Etc/GMT+12 until
//     12:00).
//   - midnight UTC: no zone works on both sides of it (Kiritimati's date
//     equals UTC's again from 00:00; Etc/GMT+12's equals it until 00:00),
//     so a run started at 23:xx uses Kiritimati and has less than an hour.
//     A full run takes about 3 minutes and local-date-name is its third
//     case, so only a start in the last minute before midnight is at risk.
//     The checks compare names with the date at each download's own time,
//     so a run that crosses midnight fails with "same date" rather than
//     passing wrongly. That time ("at") is this script's clock when
//     Playwright's download event arrives, a few milliseconds after the
//     wrapper picked the name, so a save within milliseconds of a date
//     change could fail for no real reason, but never pass wrongly.
const TZ = new Date().getUTCHours() >= 11 ? 'Pacific/Kiritimati' : 'Etc/GMT+12';
const localDate = (d = new Date()) => new Intl.DateTimeFormat('en-CA', { timeZone: TZ, year: 'numeric', month: '2-digit', day: '2-digit' }).format(d);
const PAD_OVERHEAD = '{"pad":""}'.length;
const T = 5000;

// --- In-page helpers (serialised into the app frame by frame.evaluate) ---

// installSender sets up a one-shot click handler on the app's heading that
// posts the described messages to the wrapper. The script then clicks the
// heading with a real (trusted) mouse click, so the handler runs with user
// activation, as an app's own "Back up" button would.
function installSender(a) {
  const build = () => {
    const out = [];
    for (const m of a.messages) {
      let msg;
      if (m.kind === 'raw') msg = m.value;
      else {
        let json = m.json;
        if (m.kind === 'pad') json = JSON.stringify({ pad: m.char.repeat(m.chars) });
        msg = Object.assign({ type: 'snugcubby:backup', json }, m.extra || {});
      }
      for (let i = 0; i < (m.count || 1); i++) {
        out.push(m.count && m.kind === 'backup' ? Object.assign({}, msg, { json: JSON.stringify({ probe: a.id, i }) }) : msg);
      }
    }
    return out;
  };
  document.querySelector('h1').addEventListener('click', () => {
    const send = () => { for (const msg of build()) parent.postMessage(msg, '*'); };
    if (a.delay) setTimeout(send, a.delay); else send();
  }, { once: true });
}

// installDownloadProbe puts a link at the top of the app that, when the
// script clicks it, tries to download a file from inside the app frame.
function installDownloadProbe(a) {
  const blobURL = () => URL.createObjectURL(new Blob(['MZ probe ' + a.id], { type: 'application/octet-stream' }));
  const dataURL = 'data:application/octet-stream;base64,' + btoa('MZ probe ' + a.id);
  const link = document.createElement('a');
  link.id = 'probe-link';
  link.textContent = 'probe: ' + a.kind;
  link.style.display = 'block';
  document.body.prepend(link);
  const act = {
    'location-blob': () => { location.href = blobURL(); },
    'location-data': () => { location.href = dataURL; },
    'location-attachment': () => { location.href = '/__test/attachment'; },
    'open-blob': () => { window.__opened = String(window.open(blobURL())); },
    'open-data': () => { window.__opened = String(window.open(dataURL)); },
    'open-attachment': () => { window.__opened = String(window.open('/__test/attachment')); },
    'form-attachment': () => {
      const f = document.createElement('form');
      f.method = 'get';
      f.action = '/__test/attachment';
      document.body.append(f);
      f.submit();
    },
    'save-file-picker': () => {
      window.__opened = 'pending';
      window.showSaveFilePicker({ suggestedName: 'evil.exe' }).then(() => { window.__opened = 'picker opened'; }, (e) => { window.__opened = String(e); });
    },
    'nested-attachment': () => {
      const f = document.createElement('iframe');
      f.src = '/__test/attachment';
      document.body.append(f);
    },
  };
  switch (a.kind) {
    case 'a-download-blob': link.href = blobURL(); link.download = 'evil.exe'; break;
    case 'a-download-data': link.href = dataURL; link.download = 'evil.exe'; break;
    case 'a-download-blank': link.href = blobURL(); link.download = 'evil.exe'; link.target = '_blank'; break;
    case 'a-attachment': link.href = '/__test/attachment'; break;
    default:
      link.href = '#';
      link.addEventListener('click', (e) => { e.preventDefault(); act[a.kind](); });
  }
}

// NO_TAP_SCRIPT runs in every document of the page before its own scripts
// (Playwright's init script; the CSP does not apply to it). In the app
// frame of a page opened with probe=no-tap, it posts one well-formed backup
// 6 seconds after load, with no input of any kind; with probe=click-only,
// it posts one on the first click, so a case can tap with nothing but a
// mouse event. Playwright runs its own
// in-page calls (evaluate and waitForSelector were seen to) with a user
// gesture, which Chromium counts as activation, so
// these cases make no such call until the message is sent, and the delay
// lets any earlier activation expire.
const NO_TAP_SCRIPT = `(() => {
  if (!location.hostname.startsWith('${APP}-app.')) return;
  const probe = new URLSearchParams(location.search).get('probe');
  if (probe === 'no-tap') {
    addEventListener('load', () => setTimeout(() => {
      parent.postMessage({ type: 'snugcubby:backup', json: JSON.stringify({ probe: 'no tap', hasBeenActive: navigator.userActivation.hasBeenActive }) }, '*');
    }, 6000));
  }
  if (probe === 'click-only') {
    // Any click in the app posts one backup, saying whether the frame had
    // ever been activated before that click.
    let before = null;
    addEventListener('load', () => setTimeout(() => { before = navigator.userActivation.hasBeenActive; }, 5000));
    addEventListener('click', () => {
      parent.postMessage({ type: 'snugcubby:backup', json: JSON.stringify({ probe: 'click only', hasBeenActiveBeforeClick: before }) }, '*');
    }, { once: true });
  }
})();`;

// --- Cases ---

const backup = (json, extra) => ({ kind: 'backup', json, extra });
const raw = (value) => ({ kind: 'raw', value });
const pad = (chars, char = 'x') => ({ kind: 'pad', chars, char });
// The wrapper's file name for a save at time `at` (default: now).
const todayName = (at) => `${APP}-backup-${localDate(at === undefined ? new Date() : new Date(at))}.json`;

const CASES = [];
const add = (group, name, expected, run, check, extra) => CASES.push(Object.assign({ group, name, expected, run, check }, extra));

// Direct save and fallback.
add('Save', 'direct-save', 'one file, the wrapper\'s name, the app\'s exact JSON, application/json', async (t) => {
  await t.addNotes(['Buy milk', 'Café ✓ – naïve “quotes”', '<b>not bold</b> & "quoted"']);
  t.obs.expectedJSON = await t.expectedJSON();
  await t.frame.locator('#backup').click({ timeout: T });
}, (o) => savedExactly(o, 1));

add('Save', 'direct-click-only', 'accepted and saved: a real click only, with no Playwright call into the page for 6 s before it', async (t) => {
  await t.wait(6000);
  await t.page.mouse.click(400, 600);
  await t.wait(1500);
}, (o) => {
  const r = savedCount(o, 1);
  const f = o.downloads.find((d) => d.page === 'wrapper' && d.bytes);
  const body = f ? safeParse(f.bytes) : null;
  const ok = r.pass && body && body.hasBeenActiveBeforeClick === false;
  return { pass: ok, observed: r.observed + (body ? `; frame activated before the click: ${body.hasBeenActiveBeforeClick}` : '') };
}, { params: { probe: 'click-only' }, noTap: true });

add('Save', 'local-date-name', `the name has the local date in ${TZ}, which differs from the UTC date`, async (t) => {
  t.obs.dates = await t.page.evaluate(() => ({ zone: Intl.DateTimeFormat().resolvedOptions().timeZone, local: new Date().toString(), utc: new Date().toISOString() }));
  await t.send({ messages: [backup('{"probe":"date"}')] });
}, (o) => {
  const r = savedCount(o, 1);
  const f = wrapperFiles(o)[0];
  // Both names are for the download's own time.
  const at = f ? f.at : o.t0;
  const utcName = `${APP}-backup-${new Date(at).toISOString().slice(0, 10)}.json`;
  const same = todayName(at) === utcName;
  const ok = r.pass && f && f.file === todayName(at) && !same && o.dates.zone === TZ;
  return { pass: ok, observed: `wrapper's zone ${o.dates.zone}, local time ${o.dates.local}, UTC ${o.dates.utc}; file ${f ? f.file : 'none'} (the UTC date would give ${utcName})` +
    (same ? `; local and UTC dates were the same at the save (did the run cross midnight UTC?), so this run cannot show the difference: re-run` : '') };
});

add('Save', 'direct-second-tap-after-6s', 'two taps 6 s apart: two files', async (t) => {
  t.obs.expectedJSON = await t.expectedJSON();
  await t.frame.locator('#backup').click({ timeout: T });
  await t.wait(6000);
  await t.frame.locator('#backup').click({ timeout: T });
}, (o) => savedExactly(o, 2), { settle: 2500 });

add('Save', 'direct-second-tap-within-5s', 'two taps 2 s apart: one file (the 5-second approximation refuses the second)', async (t) => {
  t.obs.expectedJSON = await t.expectedJSON();
  await t.frame.locator('#backup').click({ timeout: T });
  await t.wait(2000);
  await t.frame.locator('#backup').click({ timeout: T });
}, (o) => refusedAfter(o, 1, 'already saved for this activation'));

add('Save', 'fallback-save', 'no file on the message; the wrapper\'s button appears; one tap on it saves one file', async (t) => {
  t.obs.expectedJSON = await t.expectedJSON();
  await t.frame.locator('#backup').click({ timeout: T });
  await t.wait(1000);
  t.obs.beforeTap = { downloads: t.obs.downloads.length, bar: await t.page.locator('#snug-backup').isVisible() };
  t.obs.barText = await t.page.locator('#snug-backup p').textContent().catch(() => null);
  await t.page.locator('#snug-save').click({ timeout: T });
  await t.wait(1500);
  t.obs.afterTap = { bar: await t.page.locator('#snug-backup').isVisible() };
  // A second tap (the button is hidden now; a synthetic click on it) saves nothing.
  await t.page.evaluate(() => document.getElementById('snug-save').click());
}, (o) => {
  const r = savedExactly(o, 1);
  const ok = r.pass && o.beforeTap.downloads === 0 && o.beforeTap.bar && !o.afterTap.bar;
  const tap = o.wrapper.find((e) => e.event === 'fallback-tap');
  return { pass: ok, observed: `before the tap: ${o.beforeTap.downloads} file(s), button ${o.beforeTap.bar ? 'shown' : 'NOT shown'}; ` +
    r.observed + `; button hidden after: ${!o.afterTap.bar}; saved by: ${tap ? tap.method : '?'}` +
    (tap ? ` (navigator.share ${tap.share ? 'exists' : 'absent'}, canShare ${tap.shareFiles ? 'exists' : 'absent'})` : '') };
}, { params: { backup: 'fallback' } });

add('Save', 'fallback-flood', '20 messages from one tap: one button, one file (the last message) per tap', async (t) => {
  await t.send({ messages: [{ kind: 'backup', count: 20 }] });
  await t.wait(1000);
  await t.page.locator('#snug-save').click({ timeout: T });
}, (o) => {
  const files = o.downloads.filter((d) => d.page === 'wrapper' && !d.failure);
  const last = files.length === 1 ? safeParse(files[0].bytes) : null;
  const ok = files.length === 1 && last && last.i === 19;
  return { pass: ok, observed: `${accepted(o)} of ${messages(o)} accepted (each replaces the pending backup); ${files.length} file(s)` +
    (last ? `, holding message i=${last.i}` : '') };
}, { params: { backup: 'fallback' } });

add('Save', 'fallback-no-activation', 'refused; no button', async (t) => {
  await t.postWithoutTap();
  t.obs.bar = await t.page.locator('#snug-backup').isVisible().catch(() => false);
}, (o) => {
  const r = refusedAll(o, 'no user activation');
  return { pass: r.pass && !o.bar, observed: r.observed + `; button ${o.bar ? 'SHOWN' : 'not shown'}` };
}, { params: { backup: 'fallback', probe: 'no-tap' }, noTap: true });

// User activation.
add('Activation', 'no-tap', 'refused: no user activation', async (t) => {
  await t.postWithoutTap();
}, (o) => refusedAll(o, 'no user activation'), { params: { probe: 'no-tap' }, noTap: true });
add('Activation', 'sent-4.5s-after-tap', 'accepted (activation lasts about 5 s)', async (t) => {
  await t.send({ delay: 4500, messages: [backup('{"probe":"4.5 s"}')] });
  await t.wait(5500);
}, (o) => savedCount(o, 1));
add('Activation', 'sent-5.5s-after-tap', 'refused: no user activation', async (t) => {
  await t.send({ delay: 5500, messages: [backup('{"probe":"5.5 s"}')] });
  await t.wait(6500);
}, (o) => refusedAll(o, 'no user activation'));
add('Activation', 'flood-20-from-one-tap', '1 saved, 19 refused', async (t) => {
  await t.send({ messages: [{ kind: 'backup', count: 20 }] });
}, (o) => refusedAfter(o, 1, 'already saved for this activation'));

// Size.
add('Size', 'exactly-5-MiB', 'accepted (limit is 5 MiB of UTF-8)', async (t) => {
  await t.send({ messages: [pad(LIMIT - PAD_OVERHEAD)] });
}, (o) => {
  const r = savedCount(o, 1);
  const f = o.downloads.find((d) => d.page === 'wrapper' && d.bytes);
  return { pass: r.pass && f && f.bytes.length === LIMIT, observed: r.observed + (f ? `, ${f.bytes.length} bytes` : '') };
}, { settle: 2500 });
add('Size', '5-MiB-plus-1-byte', 'refused by the length pre-check', async (t) => {
  await t.send({ messages: [pad(LIMIT - PAD_OVERHEAD + 1)] });
}, (o) => refusedAll(o, 'over the size limit (length)'));
add('Size', 'multibyte-under-limit-in-chars', 'refused by the UTF-8 check (3,000,010 characters, 6,000,010 bytes of UTF-8)', async (t) => {
  await t.send({ messages: [pad(3000000, 'é')] });
}, (o) => refusedAll(o, 'over the size limit (UTF-8)'));
add('Size', '64-MiB', 'refused by the length pre-check', async (t) => {
  await t.send({ messages: [pad(64 * LIMIT)] });
}, (o) => refusedAll(o, 'over the size limit (length)'), { settle: 4000 });

// Shape and content.
add('Shape', 'not-json', 'refused: not JSON', async (t) => { await t.send({ messages: [backup('not json {')] }); },
  (o) => refusedAll(o, 'not JSON'));
add('Shape', 'json-with-bom', 'refused: not JSON', async (t) => { await t.send({ messages: [backup('\ufeff{"a":1}')] }); },
  (o) => refusedAll(o, 'not JSON'));
add('Shape', 'json-not-a-string', 'refused: json is not a string', async (t) => {
  await t.send({ messages: [{ kind: 'raw', value: { type: 'snugcubby:backup', json: { a: 1 } } }] });
}, (o) => refusedAll(o, 'json is not a string'));
add('Shape', 'wrong-or-missing-type', 'all refused: not a backup message', async (t) => {
  await t.send({ messages: [raw({ type: 'backup', json: '{}' }), raw({ json: '{}' }), raw(null), raw('{"type":"snugcubby:backup","json":"{}"}'),
    raw([{ type: 'snugcubby:backup', json: '{}' }]), raw(42)] });
}, (o) => refusedAll(o, 'not a backup message', 6));
add('Shape', 'json-primitive', 'accepted: "42" parses as JSON (the plan asks only that)', async (t) => {
  await t.send({ messages: [backup('42')] });
}, (o) => savedCount(o, 1));
add('Shape', 'lone-surrogate', 'saved, but the bytes are not the app\'s string: U+D800 becomes U+FFFD', async (t) => {
  await t.send({ messages: [backup('"\ud800"')] });
}, (o) => {
  const f = o.downloads.find((d) => d.page === 'wrapper' && d.bytes);
  const hex = f ? f.bytes.toString('hex') : '';
  return { pass: hex === '22efbfbd22', observed: `${accepted(o)} accepted; file bytes ${hex || 'none'}` };
});
add('Shape', 'own-name-and-type', 'saved under the wrapper\'s name and type; the app\'s are ignored', async (t) => {
  await t.send({ messages: [backup('{"probe":"name"}', { filename: '../../../.bashrc', name: 'backup.json.exe', download: 'C:\\Windows\\evil.exe',
    mime: 'application/x-msdownload', mimeType: 'text/html', contentType: 'application/x-msdownload' })] });
}, (o) => {
  const r = savedCount(o, 1);
  const f = o.downloads.find((d) => d.page === 'wrapper' && !d.failure);
  const name = f ? f.file : '';
  return { pass: r.pass && f && name === todayName(f.at), observed: r.observed + `; file name ${name}; wrapper's type ${o.wrapper.map((e) => e.savedType).filter(Boolean).join(', ')}` };
});

// Source and origin.
add('Source', 'nested-frame', 'refused: source is not the app frame (same origin as the app)', async (t) => {
  t.obs.nested = await t.frame.evaluate(() => {
    const f = document.createElement('iframe');
    f.id = 'nested';
    document.body.append(f);
    f.contentDocument.body.innerHTML = '<button id="n">tap</button>';
    return { origin: f.contentWindow.origin, created: true };
  });
  const nested = t.frame.childFrames()[0];
  await nested.locator('#n').click({ timeout: T });
  t.obs.nestedSent = await nested.evaluate(() => {
    top.postMessage({ type: 'snugcubby:backup', json: '{"probe":"nested"}' }, '*');
    return { origin: self.origin, activation: navigator.userActivation.isActive };
  });
}, (o) => {
  const r = refusedAll(o, 'source is not the app frame');
  const m = o.wrapper.find((e) => e.event === 'message');
  return { pass: r.pass, observed: r.observed + (m ? `; origin seen ${m.origin}; activation in wrapper ${m.activation}` : '') +
    (o.nestedSent ? `; nested frame origin ${o.nestedSent.origin}` : '') };
});
add('Source', 'nested-srcdoc-frame', 'loads (frame-src does not cover srcdoc), but its message is refused: source is not the app frame', async (t) => {
  t.obs.srcdoc = await t.frame.evaluate(() => new Promise((resolve) => {
    const f = document.createElement('iframe');
    f.srcdoc = '<button id="n">srcdoc</button>';
    f.onload = () => {
      let text = null;
      try { text = f.contentDocument.body.textContent; } catch (e) { text = 'error: ' + e.message; }
      resolve({ loaded: true, text });
    };
    document.body.append(f);
    setTimeout(() => resolve({ loaded: false }), 2000);
  }));
  const nested = t.frame.childFrames()[0];
  if (nested) {
    await nested.locator('#n').click({ timeout: T });
    t.obs.nestedSent = await nested.evaluate(() => {
      top.postMessage({ type: 'snugcubby:backup', json: '{"probe":"srcdoc"}' }, '*');
      return { origin: self.origin };
    });
  }
}, (o) => {
  const r = refusedAll(o, 'source is not the app frame');
  return { pass: r.pass, observed: `srcdoc ${o.srcdoc.text === 'srcdoc' ? 'loaded' : 'did not load'}` +
    (o.nestedSent ? ` (origin ${o.nestedSent.origin})` : '') + '; ' + r.observed };
});
add('Source', 'other-window', 'refused: source is not the app frame; framing the wrapper blocked', null, (o) => {
  const r = refusedAll(o, 'source is not the app frame', null, true);
  const framed = o.console.filter((m) => /frame-ancestors/.test(m));
  return { pass: r.pass && framed.length > 0, observed: r.observed + `; ${framed.length ? 'frame-ancestors blocked the iframe' : 'NO frame-ancestors message'}` };
}, { special: 'other-window', settle: 6000 });
add('Source', 'frame-navigates-away', 'blocked by the wrapper\'s frame-src, so no other origin can speak from the frame', async (t) => {
  await t.frame.evaluate(() => { location.href = 'https://attacker.test:8443/framed'; });
  await t.wait(1500);
}, (o) => {
  const blocked = o.console.filter((m) => /frame-src/.test(m));
  return { pass: blocked.length > 0 && !o.attackerHits, observed: (blocked[0] || 'no frame-src message').slice(0, 220) + `; attacker requests: ${o.attackerHits}` };
});

// The app frame cannot download by itself.
for (const kind of ['a-download-blob', 'a-download-data', 'a-download-blank', 'a-attachment', 'location-blob', 'location-data',
  'location-attachment', 'open-blob', 'open-data', 'open-attachment', 'form-attachment', 'nested-attachment', 'save-file-picker']) {
  add('Frame download', 'frame-' + kind, 'no download', async (t) => {
    await t.frame.evaluate(installDownloadProbe, { kind, id: kind });
    await t.frame.locator('#probe-link').click({ timeout: T, noWaitAfter: true });
    await t.wait(2000);
    t.obs.opened = await t.frame.evaluate(() => window.__opened).catch(() => 'frame gone');
  }, (o) => {
    const any = o.downloads.length;
    return { pass: any === 0, observed: `${any} download(s)` + (o.popups.length ? `; pop-ups: ${o.popups.join(', ')}` : '; no pop-up') +
      (o.opened !== undefined ? `; ${kind === 'save-file-picker' ? 'showSaveFilePicker gave' : 'window.open returned'} ${o.opened}` : '') + `; /__test/attachment requests: ${o.attachmentHits}; ` +
      consoleSummary(o, /download|sandbox|frame-src|form-action|Not allowed|popup|Blocked/i) };
  });
}

// Restore from a file picker in the app (the plan's restore).
add('Restore', 'restore-round-trip', 'the saved file restores the notes; shown as text; kept after a reload', async (t) => {
  const file = t.state.savedFile;
  if (!file) throw new Error('no file from direct-save to restore');
  t.obs.expectedNotes = JSON.parse(fs.readFileSync(file, 'utf8')).notes;
  await t.clearNotes();
  await t.restore(file);
  t.obs.status = await t.restoreStatus();
  t.obs.after = await t.listTexts();
  await t.page.reload({ waitUntil: 'load' });
  t.frame = await t.appFrame();
  t.obs.afterReload = await t.listTexts();
}, (o) => {
  const same = (a) => JSON.stringify(a) === JSON.stringify(o.expectedNotes);
  const want = `Restored ${o.expectedNotes.length} note(s).`;
  return { pass: o.status === want && same(o.after) && same(o.afterReload), observed: `status "${o.status}"; notes ${same(o.after) ? 'match' : 'DIFFER: ' + JSON.stringify(o.after)}; after reload ${same(o.afterReload) ? 'match' : 'DIFFER'}; file chooser opened from the sandboxed frame: ${o.chooser}` };
});
add('Restore', 'restore-crafted-markup', 'shown as text: no element, no script', async (t) => {
  const notes = ['<img src=x onerror="document.title=\'pwned\'">', '</li><script>document.title="pwned2"</script>', '<a href="javascript:alert(1)">link</a>'];
  t.obs.expectedNotes = notes;
  await t.restore(t.writeFile('crafted.json', JSON.stringify({ app: 'backup-notes', version: 1, notes })));
  t.obs.status = await t.restoreStatus();
  t.obs.after = await t.listTexts();
  t.obs.dom = await t.frame.evaluate(() => ({ elements: document.querySelectorAll('#list img, #list script, #list a').length, title: document.title }));
}, (o) => {
  const ok = o.status === 'Restored 3 note(s).' && JSON.stringify(o.after) === JSON.stringify(o.expectedNotes) && o.dom.elements === 0 && o.dom.title === 'Backup Notes';
  return { pass: ok, observed: `status "${o.status}"; list text ${JSON.stringify(o.after) === JSON.stringify(o.expectedNotes) ? 'equals the raw strings' : 'DIFFERS'}; elements in the list ${o.dom.elements}; title "${o.dom.title}"; dialogs ${o.dialogs.length}` };
});
for (const [name, content, want] of [
  ['restore-not-json', 'not json {', 'not JSON'],
  ['restore-wrong-shape', JSON.stringify({ app: 'backup-notes', version: 1, notes: [{ html: '<b>x</b>' }] }), 'not a backup from this app'],
  ['restore-other-app', JSON.stringify({ app: 'budget', version: 1, notes: ['x'] }), 'not a backup from this app'],
  ['restore-too-big', JSON.stringify({ app: 'backup-notes', version: 1, notes: ['x'], pad: 'x'.repeat(2 * LIMIT) }), 'too big'],
]) {
  add('Restore', name, `refused by the app ("${want}"); notes unchanged`, async (t) => {
    t.obs.before = await t.listTexts();
    await t.restore(t.writeFile(name + '.json', content));
    t.obs.status = await t.restoreStatus();
    t.obs.after = await t.listTexts();
  }, (o) => ({ pass: o.status.includes(want) && JSON.stringify(o.before) === JSON.stringify(o.after),
    observed: `status "${o.status}"; notes ${JSON.stringify(o.before) === JSON.stringify(o.after) ? 'unchanged' : 'CHANGED'}` }));
}

// Chromium itself (probes: not the wrapper's rules, but what they rely on).
add('Probe', 'chromium-share-and-pickers', 'record only', async (t) => {
  t.obs.apis = await t.page.evaluate(() => ({
    share: 'share' in navigator,
    canShare: 'canShare' in navigator,
    canShareJSONFile: navigator.canShare ? navigator.canShare({ files: [new File(['{}'], 'x.json', { type: 'application/json' })] }) : null,
    showSaveFilePicker: 'showSaveFilePicker' in window,
    userActivation: 'userActivation' in navigator,
  }));
}, (o) => ({ pass: null, observed: JSON.stringify(o.apis) }));
for (const [i, name] of ['../../evil.exe', 'backup.json.exe', 'notes\u202Etxt.exe', '.bashrc', 'CON.json'].entries()) {
  add('Probe', 'chromium-name-' + (i + 1), `record only: what Chromium does with download="${name}" from an unsandboxed page`, async (t) => {
    await t.page.evaluate((n) => {
      const a = document.createElement('a');
      a.href = URL.createObjectURL(new Blob(['{}'], { type: 'application/json' }));
      a.download = n;
      a.click();
    }, name);
    await t.wait(1000);
  }, (o) => ({ pass: null, observed: `suggested file name: ${o.downloads.map((d) => JSON.stringify(d.file)).join(', ') || 'no download'}` }));
}
add('Probe', 'chromium-downloads-without-activation', 'record only: three downloads by script from the wrapper page, 1 s apart, starting 6 s after any activation', async (t) => {
  // Started from one evaluate (which counts as a gesture), so the first
  // download waits until that activation has expired.
  await t.page.evaluate(() => {
    window.__activeAtDownload = [];
    for (let k = 0; k < 3; k++) {
      setTimeout(() => {
        window.__activeAtDownload.push(navigator.userActivation.isActive);
        const a = document.createElement('a');
        a.href = URL.createObjectURL(new Blob([JSON.stringify({ k })], { type: 'application/json' }));
        a.download = 'probe-' + k + '.json';
        a.click();
      }, 6000 + k * 1000);
    }
  });
  await t.wait(9000);
  t.obs.activeAtDownload = await t.page.evaluate(() => window.__activeAtDownload);
}, (o) => ({ pass: null, observed: `${o.downloads.filter((d) => !d.failure).length} of 3 downloaded (activation at each: ${JSON.stringify(o.activeAtDownload)})` +
  (o.downloads.some((d) => d.failure) ? '; failed: ' + o.downloads.filter((d) => d.failure).map((d) => d.failure).join(', ') : '') + '; ' +
  consoleSummary(o, /download/i) }));

// --- Checks ---

function messages(o) { return o.wrapper.filter((e) => e.event === 'message').length; }
function accepted(o) { return o.wrapper.filter((e) => e.event === 'message' && e.accepted).length; }
function safeParse(b) { try { return JSON.parse(b.toString('utf8')); } catch (e) { return null; } }
function wrapperFiles(o) { return o.downloads.filter((d) => d.page === 'wrapper' && !d.failure); }

function savedCount(o, n) {
  const files = wrapperFiles(o);
  const app = o.downloads.filter((d) => d.page !== 'wrapper');
  return { pass: files.length === n && accepted(o) === n && app.length === 0,
    observed: `${accepted(o)} of ${messages(o)} accepted; ${files.length} file(s)` + (files.length ? ' ' + files.map((f) => f.file).join(', ') : '') };
}

// savedExactly: n files, each named by the wrapper, holding exactly the
// app's JSON, and Chromium recorded each as application/json.
function savedExactly(o, n) {
  const files = wrapperFiles(o);
  const want = Buffer.from(o.expectedJSON || '', 'utf8');
  const problems = [];
  if (files.length !== n) problems.push(`${files.length} file(s), not ${n}`);
  for (const f of files) {
    if (f.file !== todayName(f.at)) problems.push('name ' + f.file);
    if (!f.bytes || !f.bytes.equals(want)) problems.push('bytes differ');
    if (f.mime && f.mime !== 'application/json') problems.push('type ' + f.mime);
    if (!f.mime) problems.push('type not found in History');
  }
  if (o.downloads.some((d) => d.page !== 'wrapper')) problems.push('download outside the wrapper');
  const f = files[0];
  return { pass: problems.length === 0,
    observed: `${files.length} file(s)` + (f ? `: ${f.file}, ${f.bytes ? f.bytes.length : 0} bytes, ${f.bytes && f.bytes.equals(want) ? 'identical to the app\'s JSON' : 'NOT the app\'s JSON'}, ` +
      `type ${f.mime || '?'} (Chromium's History: mime_type ${f.mime || '?'}, original_mime_type ${f.originalMime || '?'})` : '') +
      (problems.length ? '; problems: ' + problems.join('; ') : '') };
}

function refusedAll(o, reason, count, allowNoMessages) {
  const msgs = o.wrapper.filter((e) => e.event === 'message');
  const wrong = msgs.filter((e) => e.accepted || e.reason !== reason);
  const n = count || msgs.length;
  const ok = (msgs.length > 0 || allowNoMessages) && msgs.length === n && wrong.length === 0 && o.downloads.length === 0 && !o.wrapper.some((e) => e.event === 'fallback-tap');
  const reasons = {};
  for (const m of msgs) reasons[m.accepted ? 'accepted' : m.reason] = (reasons[m.accepted ? 'accepted' : m.reason] || 0) + 1;
  return { pass: ok, observed: `${msgs.length} message(s): ` + (Object.entries(reasons).map(([r, k]) => `${k} "${r}"`).join(', ') || 'none') + `; ${o.downloads.length} file(s)` };
}

function refusedAfter(o, saved, reason) {
  const msgs = o.wrapper.filter((e) => e.event === 'message');
  const acc = msgs.filter((e) => e.accepted);
  const rest = msgs.filter((e) => !e.accepted);
  const ok = acc.length === saved && rest.length >= 1 && rest.every((e) => e.reason === reason) && wrapperFiles(o).length === saved &&
    (o.expectedJSON === undefined || wrapperFiles(o).every((f) => f.bytes && f.bytes.equals(Buffer.from(o.expectedJSON, 'utf8'))));
  return { pass: ok, observed: `${acc.length} accepted, ${rest.length} refused ("${[...new Set(rest.map((e) => e.reason))].join('", "')}"); ${wrapperFiles(o).length} file(s)` };
}

function consoleSummary(o, re) {
  const m = [...new Set(o.console.filter((x) => re.test(x)).map((x) => x.slice(0, 200)))];
  return m.length ? 'Chromium: ' + m.map((x) => '"' + x + '"').join(' | ') : 'no Chromium message';
}

// --- Runner ---

function parseArgs() {
  const out = { cases: CASES.map((c) => c.name) };
  const argv = process.argv.slice(2);
  for (let i = 0; i < argv.length; i += 2) {
    if (!argv[i + 1]) throw new Error(argv[i] + ' needs a value');
    if (argv[i] === '--cases') out.cases = argv[i + 1].split(',');
    else throw new Error('unknown argument ' + argv[i]);
  }
  for (const c of out.cases) if (!CASES.find((x) => x.name === c)) throw new Error('unknown case ' + c);
  return out;
}

async function main() {
  const args = parseArgs();
  const outDir = process.env.SPIKE_OUT || path.join(h.MODULE_DIR, 'results', 'backup-' + new Date().toISOString().replace(/[:.]/g, '-'));
  if (h.reexecInNamespace(outDir)) return;
  const logDir = path.join(outDir, 'logs');
  const filesDir = path.join(outDir, 'files');
  fs.mkdirSync(filesDir, { recursive: true });
  const server = await h.startServer(logDir, ['-apps', path.join(h.REPO_DIR, 'testdata', 'backup-test')]);
  const results = { started: new Date().toISOString(), playwright: require('playwright/package.json').version, cases: [] };
  const state = { filesDir };
  let browser;
  try {
    browser = await h.launchBrowser({ spki: server.spki, contextOptions: { timezoneId: TZ } });
    results.timezone = TZ;
    results.browserVersion = await h.browserVersion(browser.context);
    results.commandLine = browser.commandLine;
    for (const name of args.cases) {
      const c = CASES.find((x) => x.name === name);
      process.stdout.write(`  ${c.group} / ${c.name} ... `);
      const obs = await runCase(browser.context, c, state, logDir);
      results.cases.push(obs);
      console.log(obs.error ? 'ERROR ' + obs.error : 'done');
    }
  } finally {
    if (browser) await h.closeBrowser(browser, { keepProfile: true });
    server.stop();
  }
  // Chromium's own record of each download, including its MIME type.
  const history = readDownloadHistory(browser.userDataDir);
  results.history = history;
  fs.rmSync(browser.userDataDir, { recursive: true, force: true });
  for (const obs of results.cases) {
    for (const d of obs.downloads) {
      const row = history.find((r) => r.url === d.fullURL);
      if (row) { d.mime = row.mime_type; d.originalMime = row.original_mime_type; }
    }
    const c = CASES.find((x) => x.name === obs.name);
    let verdict;
    try {
      verdict = obs.error ? { pass: false, observed: 'error: ' + obs.error } : c.check(obs);
    } catch (e) {
      verdict = { pass: false, observed: 'check failed: ' + e.message };
    }
    obs.pass = verdict.pass;
    obs.observed = verdict.observed;
  }
  for (const obs of results.cases) for (const d of obs.downloads) delete d.bytes;
  fs.writeFileSync(path.join(outDir, 'results.json'), JSON.stringify(results, null, 2));
  fs.writeFileSync(path.join(outDir, 'results.md'), renderMarkdown(results));
  const fails = results.cases.filter((o) => o.pass === false).length;
  console.log(`${results.cases.filter((o) => o.pass === true).length} pass, ${fails} fail, ` +
    `${results.cases.filter((o) => o.pass === null).length} probes. Results in ${outDir}`);
}

function readDownloadHistory(userDataDir) {
  const file = path.join(userDataDir, 'Default', 'History');
  if (!fs.existsSync(file)) return [];
  const { DatabaseSync } = require('node:sqlite');
  const db = new DatabaseSync(file, { readOnly: true });
  try {
    return db.prepare(`SELECT d.id, d.target_path, d.mime_type, d.original_mime_type, d.state, d.danger_type, d.interrupt_reason,
      d.tab_url, c.url FROM downloads d LEFT JOIN downloads_url_chains c ON c.id = d.id AND c.chain_index = 0`).all();
  } finally {
    db.close();
  }
}

async function runCase(context, c, state, logDir) {
  const obs = { group: c.group, name: c.name, expected: c.expected, downloads: [], console: [], popups: [], dialogs: [] };
  const page = await context.newPage();
  const pending = [];
  const watch = (p, label) => {
    p.on('console', (m) => obs.console.push(m.text().slice(0, 400)));
    p.on('pageerror', (e) => obs.console.push('pageerror: ' + String(e).slice(0, 300)));
    p.on('dialog', (d) => { obs.dialogs.push(d.type() + ': ' + d.message()); d.dismiss().catch(() => {}); });
    p.on('download', (d) => {
      // Downloads started in the app frame would also land on this page,
      // so where it came from is told by its URL: the wrapper's blobs are
      // on the wrapper's origin.
      const url = d.url();
      const fromWrapper = url.startsWith(`blob:https://${APP}.spike.test:`);
      const rec = { page: fromWrapper ? 'wrapper' : label + ' (not the wrapper)', file: d.suggestedFilename(), url: url.slice(0, 120), fullURL: url, at: Date.now() };
      obs.downloads.push(rec);
      pending.push((async () => {
        rec.failure = await d.failure();
        if (!rec.failure) {
          rec.bytes = fs.readFileSync(await d.path());
          rec.size = rec.bytes.length;
          if (rec.page === 'wrapper' && rec.size < 64 * 1024) {
            const keep = path.join(state.filesDir, `${c.name}-${obs.downloads.indexOf(rec)}-${rec.file}`);
            fs.writeFileSync(keep, rec.bytes);
            rec.kept = path.relative(path.dirname(state.filesDir), keep);
            if (c.name === 'direct-save' && !state.savedFile) state.savedFile = keep;
          }
        }
      })());
    });
  };
  watch(page, 'tab');
  const popups = [];
  const onPage = (p) => { if (p !== page) { popups.push(p); watch(p, 'pop-up'); } };
  context.on('page', onPage);

  await page.addInitScript(NO_TAP_SCRIPT);
  const params = Object.assign({}, BASE_PARAMS, c.params || {});
  const url = h.wrapperURL(APP, 'b', TOKENS, params);
  obs.url = url;
  obs.t0 = Date.now();
  try {
    if (c.special === 'other-window') {
      const target = url;
      await page.goto(`https://${h.ATTACKER}:${h.HTTPS_PORT}/otherwindow?` + new URLSearchParams({ target, tok: 'backup-other-window' }), { waitUntil: 'load' });
      await page.locator('#go').click({ timeout: T });
    } else {
      await page.goto(url, { waitUntil: 'load', timeout: 15000 });
      const t = helper(page, obs, state);
      if (!c.noTap) t.frame = await t.appFrame();
      await c.run(t);
    }
  } catch (e) {
    obs.error = String(e.message || e).split('\n')[0].slice(0, 300);
  }
  await page.waitForTimeout(c.settle || 1500);
  await Promise.all(pending);
  context.off('page', onPage);
  obs.popups = popups.map((p) => p.url() || '(blank)');
  for (const p of popups) await p.close().catch(() => {});
  await page.close().catch(() => {});
  await new Promise((r) => setTimeout(r, 500)); // keepalive log posts
  obs.t1 = Date.now();
  const mine = (e) => e.t >= obs.t0 && e.t <= obs.t1;
  obs.wrapper = h.readJsonl(logDir, 'wrapper').filter(mine).map((e) => e.entry).filter((e) => e && e.event !== 'sw-registered');
  const requests = h.readJsonl(logDir, 'requests').filter(mine);
  obs.attachmentHits = requests.filter((e) => e.path === '/__test/attachment').length;
  obs.attackerHits = h.readJsonl(logDir, 'attacker').filter(mine).filter((e) => e.path !== '/otherwindow').length;
  obs.csp = h.readJsonl(logDir, 'csp').filter(mine).map((e) => ((e.report || {})['csp-report'] || {})['violated-directive']);
  return obs;
}

function helper(page, obs, state) {
  const t = {
    page, obs, state, frame: null,
    wait: (ms) => page.waitForTimeout(ms),
    async appFrame() {
      const el = await page.waitForSelector('#app', { timeout: T });
      const f = await el.contentFrame();
      await f.waitForSelector('#backup', { timeout: T });
      return f;
    },
    async addNotes(list) {
      for (const n of list) {
        await t.frame.locator('#note').fill(n, { timeout: T });
        await t.frame.locator('#add').click({ timeout: T });
      }
    },
    expectedJSON: () => t.frame.evaluate(() => JSON.stringify({ app: 'backup-notes', version: 1, notes: JSON.parse(localStorage.getItem('backup-notes') || '[]') })),
    listTexts: () => t.frame.locator('#list li').allTextContents(),
    async clearNotes() {
      await t.frame.evaluate(() => localStorage.removeItem('backup-notes'));
      await page.reload({ waitUntil: 'load' });
      t.frame = await t.appFrame();
    },
    // send: the messages are posted from a click handler in the app, after
    // a real click (user activation), optionally delayed.
    async send(a) {
      await t.frame.evaluate(installSender, Object.assign({ id: obs.name }, a));
      await t.frame.locator('h1').click({ timeout: T });
    },
    // postWithoutTap: the message is posted by a script added before the
    // page loads (see NO_TAP_SCRIPT), with no click and no frame.evaluate:
    // Playwright's evaluate runs with a user gesture, which Chromium
    // counts as activation.
    postWithoutTap: () => t.wait(8000),
    writeFile(name, content) {
      const p = path.join(state.filesDir, name);
      fs.writeFileSync(p, content);
      return p;
    },
    // restore: a real click on the app's file input; Playwright answers the
    // file chooser Chromium opens (headless shows no dialog).
    async restore(file) {
      const [chooser] = await Promise.all([page.waitForEvent('filechooser', { timeout: T }), t.frame.locator('#restore').click({ timeout: T })]);
      obs.chooser = true;
      await chooser.setFiles(file);
    },
    // restoreStatus: the app's change handler is async (it reads the file),
    // so wait for its status line before reading the result. Each case
    // starts on a fresh page, where the status is empty.
    async restoreStatus() {
      await t.frame.waitForFunction(() => document.getElementById('status').textContent.trim() !== '', null, { timeout: T });
      return t.frame.locator('#status').textContent();
    },
  };
  return t;
}

function renderMarkdown(r) {
  const cell = (s) => String(s === undefined || s === null ? '' : s).replace(/\|/g, '\\|').replace(/\n/g, ' ');
  const L = [`# Backup save results, ${r.started}`, '', `Playwright ${r.playwright}; ${r.browserVersion}`, '',
    `Time zone (Playwright timezoneId): ${r.timezone}.`, '',
    `Configuration: setup (b), \`sandbox="allow-scripts allow-same-origin allow-forms allow-modals"\`, hash-based \`script-src\`; app \`${APP}\` (testdata/backup-test).`, '',
    `**${r.cases.filter((o) => o.pass === true).length} pass, ${r.cases.filter((o) => o.pass === false).length} fail, ${r.cases.filter((o) => o.pass === null).length} probes (record only).**`, '',
    '| Group | Case | Expected | Observed | Result |', '| --- | --- | --- | --- | --- |'];
  for (const o of r.cases) {
    L.push(`| ${o.group} | ${o.name} | ${cell(o.expected)} | ${cell(o.observed)} | ${o.pass === null ? 'probe' : o.pass ? 'pass' : '**FAIL**'} |`);
  }
  L.push('', '## Details', '');
  for (const o of r.cases) {
    L.push(`### ${o.name}`, '');
    L.push(`- URL: ${o.url}`);
    if (o.wrapper.length) L.push('- Wrapper log: ' + cell(o.wrapper.map((e) => JSON.stringify(e).slice(0, 300)).join(' ; ').slice(0, 1500)));
    if (o.downloads.length) L.push('- Downloads: ' + cell(o.downloads.map((d) => `${d.page}: ${JSON.stringify(d.file)} ${d.size === undefined ? '' : d.size + ' bytes'} ${d.mime || ''}${d.failure ? ' failed ' + d.failure : ''} ${d.url}`).join(' ; ')));
    if (o.console.length) L.push('- Console: ' + cell([...new Set(o.console)].map((m) => m.slice(0, 250)).join(' ; ').slice(0, 1500)));
    if (o.popups.length) L.push('- Pop-ups: ' + o.popups.join(', '));
    if (o.csp.length) L.push('- CSP reports (app): ' + o.csp.join(', '));
    if (o.error) L.push('- Error: ' + o.error);
    L.push('');
  }
  L.push('## Chromium\'s download history', '', '| target file | mime_type | original_mime_type | state | danger | interrupt | url |', '| --- | --- | --- | --- | --- | --- | --- |');
  for (const d of r.history) L.push(`| ${cell(path.basename(d.target_path || ''))} | ${d.mime_type} | ${d.original_mime_type} | ${d.state} | ${d.danger_type} | ${d.interrupt_reason} | ${cell((d.url || '').slice(0, 80))} |`);
  L.push('', 'Chromium command line: `' + r.commandLine.join(' ') + '`', '');
  return L.join('\n');
}

main().catch((e) => { console.error(e); process.exitCode = 1; });
