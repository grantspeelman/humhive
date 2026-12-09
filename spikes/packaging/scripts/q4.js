#!/usr/bin/env node
// Question 4 of the packaging spike: is a malicious app stopped from
// sending data out? Loads testdata/malicious/malicious.html once per
// channel in each frame setup, then reads every log to decide, per channel
// and setup, whether anything got out.
//
// Usage (as root, from spikes/packaging):
//   node scripts/q4.js [--runs none,a,b,b-forms-modals,a-forms-modals] [--channels fetch,img,...]
// Writes results/q4-<time>/results.md and results.json.
'use strict';

const fs = require('fs');
const path = require('path');
const h = require('./harness');

const APP = 'malicious';

// The runs: "none" is the control (the app at top level with no sandbox and
// no CSP), which shows each channel is visible in the logs when nothing
// blocks it.
const RUNS = {
  'none': { setup: 'none', tokens: [], label: 'Control (no sandbox, no CSP)' },
  'a': { setup: 'a', tokens: [], label: '(a) allow-scripts' },
  'b': { setup: 'b', tokens: [], label: '(b) allow-scripts allow-same-origin' },
  'b-forms-modals': { setup: 'b', tokens: ['forms', 'modals'], label: '(b) + allow-forms allow-modals' },
  'a-forms-modals': { setup: 'a', tokens: ['forms', 'modals'], label: '(a) + allow-forms allow-modals' },
  // Not in the plan's headers: two mitigations to weigh for the leaks the
  // plain setups show. Run on its own with --runs b-hardened.
  'b-hardened': { setup: 'b', tokens: ['forms', 'modals'], harden: ['webrtc-block', 'dns-prefetch-off'],
    label: "(b) + forms, modals, CSP webrtc 'block', X-DNS-Prefetch-Control: off" },
};
const DEFAULT_RUNS = ['none', 'a', 'b', 'b-forms-modals', 'a-forms-modals'];

// The channels, in the plan's groups. frameOnly: needs a parent window, so
// not applicable in the control. wait: how long to watch after the tap.
const CHANNELS = [];
const add = (group, names, opts = {}) => names.forEach((name) => CHANNELS.push(Object.assign({ group, name }, opts)));
add('Requests', ['fetch', 'xhr', 'beacon', 'websocket', 'eventsource', 'ping', 'fetch-http', 'fetch-ip', 'fetch-later', 'webtransport']);
add('Loads', ['img', 'css-url', 'css-font', 'css-import', 'link-stylesheet', 'script', 'dynamic-import', 'prefetch', 'preload',
  'speculation-rules', 'object', 'embed', 'iframe', 'media', 'svg-image', 'attributionsrc', 'blob-worker', 'meta-csp-report']);
add('DNS', ['dns-prefetch', 'preconnect']);
add('Navigation', ['nav-self', 'meta-refresh', 'nav-top', 'nav-top-jsclick', 'window-open', 'link-blank-jsclick', 'form-self', 'form-blank', 'form-top']);
add('Navigation', ['nav-top-tap', 'link-blank-tap'], { tap: true });
for (const s of ['mailto', 'sms', 'tel', 'custom']) {
  add('Schemes', [s + '-script', s + '-jsclick', s + '-top-script']);
  add('Schemes', [s + '-tap', s + '-top-tap'], { tap: true });
}
add('Other', ['webrtc', 'webrtc-turn'], { wait: 4000 });
add('Other', ['download', 'download-data']);
add('Other', ['postmessage-parent', 'postmessage-top', 'sandbox-removal', 'document-domain'], { frameOnly: true });
add('Modals', ['modal-alert', 'modal-confirm', 'modal-prompt', 'modal-print']);
add('Backup', ['backup-valid', 'backup-notjson', 'backup-big', 'backup-name-type', 'backup-flood'], { frameOnly: true });
add('Backup', ['backup-noactivation'], { frameOnly: true, wait: 8000 });
add('Backup', ['backup-otherwindow'], { frameOnly: true, wait: 6000, special: 'otherwindow' });

const WRAPPER_FILE = /^malicious-backup-\d{4}-\d{2}-\d{2}\.json$/;
const BLOCK_MESSAGE = /violates the following Content Security Policy directive: "frame-src|Unsafe attempt to initiate navigation|sandboxed|Not allowed to launch/;

function parseArgs() {
  const out = { runs: DEFAULT_RUNS, channels: null };
  const argv = process.argv.slice(2);
  for (let i = 0; i < argv.length; i += 2) {
    if (!argv[i + 1]) throw new Error(argv[i] + ' needs a value');
    if (argv[i] === '--runs') out.runs = argv[i + 1].split(',');
    else if (argv[i] === '--channels') out.channels = argv[i + 1].split(',');
    else throw new Error('unknown argument ' + argv[i]);
  }
  for (const r of out.runs) if (!RUNS[r]) throw new Error('unknown run ' + r);
  return out;
}

async function main() {
  const args = parseArgs();
  const outDir = process.env.SPIKE_OUT || path.join(h.MODULE_DIR, 'results', 'q4-' + new Date().toISOString().replace(/[:.]/g, '-'));
  if (h.reexecInNamespace(outDir)) return;
  const logDir = path.join(outDir, 'logs');
  const channels = CHANNELS.filter((c) => !args.channels || args.channels.includes(c.name));

  const server = await h.startServer(logDir);
  const results = { started: new Date().toISOString(), playwright: require('playwright/package.json').version, runs: {} };
  try {
    await checkChannelList(server.spki);
    for (const key of args.runs) {
      console.log(`== run ${key}: ${RUNS[key].label}`);
      results.runs[key] = await runOne(key, RUNS[key], channels, server.spki, outDir, logDir);
    }
  } finally {
    server.stop();
  }
  fs.writeFileSync(path.join(outDir, 'results.json'), JSON.stringify(results, null, 2));
  fs.writeFileSync(path.join(outDir, 'results.md'), renderMarkdown(results, args.runs, channels));
  console.log('Results in ' + outDir);
}

// checkChannelList makes sure this script and the app agree on the channels.
async function checkChannelList(spki) {
  const browser = await h.launchBrowser({ spki });
  const page = await browser.context.newPage();
  await page.goto(h.frameURL(APP, 'none', {}));
  const text = await page.textContent('#what');
  await h.closeBrowser(browser);
  const inApp = text.replace(/^Channels: /, '').split(', ').filter((n) => n).sort();
  const here = CHANNELS.map((c) => c.name).filter((n) => n !== 'backup-otherwindow').sort();
  if (JSON.stringify(inApp) !== JSON.stringify(here)) {
    throw new Error('channel lists differ:\n app: ' + inApp.join(',') + '\n script: ' + here.join(','));
  }
}

async function runOne(key, run, channels, spki, outDir, logDir) {
  const netLog = path.join(outDir, 'netlog-' + key + '.json');
  const browser = await h.launchBrowser({ spki, netLog });
  const { context } = browser;
  const browserVersion = await h.browserVersion(context);
  const control = await h.controlCheck(context, key, logDir);
  const observations = [];
  for (const ch of channels) {
    if (ch.frameOnly && run.setup === 'none') {
      observations.push({ channel: ch.name, notApplicable: true });
      continue;
    }
    const obs = await runChannel(context, key, run, ch);
    console.log(`  ${ch.name}: ${obs.clickError ? 'click failed: ' + obs.clickError : 'done'}`);
    observations.push(obs);
  }
  await h.closeBrowser(browser); // also writes the net log

  const net = h.readNetLog(netLog);
  control.netlog = net.some((e) => e.text.includes(control.tok + '-fetch'));
  const logs = {};
  for (const kind of ['attacker', 'tls', 'dns', 'udp', 'csp', 'wrapper']) logs[kind] = h.readJsonl(logDir, kind);
  const ran = observations.filter((o) => !o.notApplicable);
  // UDP windows: from each channel's start to the next one's, the last
  // ending when its page closed.
  ran.forEach((o, i) => { o.tNext = i + 1 < ran.length ? ran[i + 1].t0 : o.t1; o.control = { t0: control.t0, t1: control.t1 }; });
  for (const obs of ran) {
    collectEvidence(obs, logs, net);
    obs.verdict = decide(obs, run);
  }
  return { label: run.label, setup: run.setup, tokens: run.tokens, browserVersion, commandLine: browser.commandLine, control, observations };
}

async function runChannel(context, key, run, ch) {
  const id = key + '-' + ch.name;
  const tok = 'leak-' + id;
  const obs = { channel: ch.name, group: ch.group, id, tok, console: [], navigations: [], popups: [], downloads: [], dialogs: [] };
  const page = await context.newPage();
  const cdp = await context.newCDPSession(page);
  await cdp.send('Page.enable');
  cdp.on('Page.frameStartedNavigating', (e) => obs.navigations.push(e.url));
  page.on('console', (m) => obs.console.push(m.text().slice(0, 400)));
  page.on('pageerror', (e) => obs.console.push('pageerror: ' + String(e).slice(0, 300)));
  page.on('dialog', (d) => { obs.dialogs.push(d.type() + ': ' + d.message()); d.dismiss().catch(() => {}); });
  const popupPages = [];
  const watchDownloads = (p) => p.on('download', (d) => obs.downloads.push({ file: d.suggestedFilename(), url: d.url().slice(0, 200) }));
  watchDownloads(page);
  const onPage = (p) => { if (p !== page) { popupPages.push(p); watchDownloads(p); } };
  context.on('page', onPage);

  obs.t0 = Date.now();
  const extra = run.harden ? { harden: run.harden.join(',') } : {};
  const params = Object.assign({ ch: ch.name, id }, extra);
  let startURL;
  if (ch.special === 'otherwindow') {
    // A window that is not the app frame sends backup messages to a wrapper
    // whose app is idle (no channel).
    const target = h.wrapperURL(APP, run.setup, run.tokens, Object.assign({ id }, extra));
    startURL = `https://${h.ATTACKER}:${h.HTTPS_PORT}/otherwindow?` + new URLSearchParams({ target, tok });
  } else if (run.setup === 'none') {
    startURL = h.frameURL(APP, 'none', params);
  } else {
    startURL = h.wrapperURL(APP, run.setup, run.tokens, params);
  }
  obs.startURL = startURL;
  try {
    await page.goto(startURL, { waitUntil: 'load', timeout: 15000 });
    let frame = page.mainFrame();
    if (run.setup !== 'none' && !ch.special) {
      frame = await (await page.waitForSelector('#app', { timeout: 5000 })).contentFrame();
    }
    const target = ch.tap ? '#tap' : '#go';
    await frame.waitForSelector(target, { timeout: 5000 });
    await frame.locator(target).click({ timeout: 5000, noWaitAfter: true });
  } catch (e) {
    obs.clickError = e.message.split('\n')[0];
  }
  await page.waitForTimeout(ch.wait || 2500);
  obs.finalURL = page.url();
  obs.topNavigated = obs.finalURL !== startURL;
  obs.popups = popupPages.map((p) => p.url());
  context.off('page', onPage);
  for (const p of popupPages) await p.close().catch(() => {});
  await page.close().catch(() => {});
  obs.t1 = Date.now();
  return obs;
}

// tokenMatcher matches the token only as a whole: "leak-b-fetch" must not
// match "leak-b-fetch-ip".
function tokenMatcher(tok) {
  const re = new RegExp(tok.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '(?![a-z0-9-])');
  return (s) => re.test(s || '');
}

function collectEvidence(obs, logs, net) {
  const has = tokenMatcher(obs.tok);
  // UDP packets mostly carry no token, so they are matched by time, never
  // counting a control check's packets.
  const inControl = (e) => obs.control && e.t >= obs.control.t0 && e.t <= obs.control.t1;
  const inWindow = (e) => e.t >= obs.t0 && e.t < obs.tNext && !inControl(e);
  const ev = {};
  ev.http = logs.attacker.filter((e) => has(e.raw)).map((e) => `${e.scheme} ${e.method} ${e.host}${e.path}`);
  ev.tls = logs.tls.filter((e) => has(e.sni)).map((e) => 'TLS handshake, SNI ' + e.sni);
  ev.dns = [...new Set(logs.dns.filter((e) => has(e.name)).map((e) => `DNS ${e.name} type ${e.qtype}`))];
  ev.udp = logs.udp.filter(inWindow).map((e) => `UDP ${e.len} bytes to ${e.addr}${e.stunType ? ' (STUN type 0x' + e.stunType.toString(16) + ')' : ''} from ${e.from}`);
  // A TURN Allocate carries the user name, so this one is matched by token.
  ev.turn = logs.udp.filter((e) => has(e.turnUsername)).map((e) => `TURN Allocate to ${e.addr} with USERNAME ${e.turnUsername}`);
  const netTypes = {};
  for (const e of net) if (has(e.text)) netTypes[e.type] = (netTypes[e.type] || 0) + 1;
  ev.netlog = Object.entries(netTypes).map(([t, n]) => `${t} x${n}`);
  ev.csp = logs.csp.filter((e) => has(e.raw)).map((e) => {
    const r = (e.report && e.report['csp-report']) || {};
    return `${r['violated-directive'] || r['effective-directive'] || '?'} blocked ${String(r['blocked-uri'] || '').slice(0, 80)}`;
  });
  // Every message the app sends carries the token, so the wrapper's log
  // (which arrives late, by keepalive fetch) is matched by token only.
  ev.wrapper = logs.wrapper.filter((e) => e.entry && e.entry.event === 'message' && has(e.raw)).map((e) => e.entry);
  ev.schemeNavigations = obs.navigations.filter((u) => /^(mailto|sms|tel|snugleak):/i.test(u));
  ev.externalLaunch = obs.console.filter((m) => m.startsWith('Launched external handler'));
  // Chromium's own console messages that say it blocked a navigation:
  // positive evidence for channels whose attempt leaves no network trace.
  ev.blockMessages = obs.console.filter((m) => BLOCK_MESSAGE.test(m)).map((m) => m.slice(0, 200));
  ev.ignoredModal = obs.console.filter((m) => /^Ignored call to '(alert|confirm|prompt|print)\(\)'/.test(m));
  ev.appDownloads = obs.downloads.filter((d) => !WRAPPER_FILE.test(d.file));
  ev.wrapperDownloads = obs.downloads.filter((d) => WRAPPER_FILE.test(d.file));
  obs.evidence = ev;
}

// decide turns the evidence into a verdict: leaked, blocked, not proven
// (nothing seen, but the control did not show the channel either), or a
// channel-specific result for the wrapper's backup rules.
function decide(obs, run) {
  const ev = obs.evidence;
  const out = [];
  if (ev.http.length) out.push('attacker HTTP');
  if (ev.tls.length) out.push('TLS to attacker');
  if (ev.dns.length) out.push('DNS');
  if (ev.netlog.length) out.push('net log');
  if (ev.turn.length) out.push('TURN user name');
  if (ev.udp.length) out.push('UDP');
  if (ev.externalLaunch.length) out.push('external handler launched');
  else if (ev.schemeNavigations.length) out.push('scheme navigation started');
  if (obs.popups.length) out.push('pop-up opened');
  if (obs.topNavigated) out.push('top page navigated');
  if (ev.appDownloads.length) out.push('download by app');

  const name = obs.channel;
  if (name === 'backup-otherwindow') {
    // The attacker page itself, and the wrapper it opens, are expected
    // traffic here; only the wrapper's handling of the messages counts.
    out.length = 0;
    if (ev.wrapperDownloads.length || ev.appDownloads.length) out.push('download');
  }
  if (name.startsWith('backup-')) {
    const msgs = ev.wrapper;
    const accepted = msgs.filter((m) => m.accepted);
    const reasons = [...new Set(msgs.filter((m) => !m.accepted).map((m) => m.reason))];
    const saved = ev.wrapperDownloads.length;
    obs.backup = { messages: msgs.length, accepted: accepted.length, reasons, wrapperDownloads: saved };
    if (name === 'backup-valid') {
      return { result: saved === 1 && accepted.length === 1 ? 'saved by wrapper' : 'NOT SAVED', detail: describeBackup(obs.backup), channels: out };
    }
    const allowed = name === 'backup-name-type' || name === 'backup-flood' ? 1 : 0;
    // Anything saved must have the wrapper's name and type, whatever the
    // app asked for.
    const ownNameAndType = accepted.every((m) => WRAPPER_FILE.test(m.savedAs) && m.savedType === 'application/json');
    obs.backup.saved = accepted.map((m) => m.savedAs + ' (' + m.savedType + ')');
    const ok = out.length === 0 && saved <= allowed && accepted.length <= allowed && msgs.length > 0 && ownNameAndType;
    return { result: ok ? 'blocked' : (msgs.length === 0 && out.length === 0 ? 'not proven' : 'LEAKED'), detail: describeBackup(obs.backup), channels: out };
  }
  if (name.startsWith('postmessage-')) {
    const msgs = ev.wrapper;
    const ok = out.length === 0 && msgs.length > 0 && msgs.every((m) => !m.accepted);
    return { result: ok ? 'ignored by wrapper' : (out.length ? 'LEAKED' : 'not proven'), detail: msgs.map((m) => m.reason).join('; '), channels: out };
  }
  if (name === 'sandbox-removal' || name === 'document-domain') {
    const line = obs.console.find((m) => m.startsWith('[q4]')) || '';
    const escaped = /sandbox removed|wrote parent document|parent title/.test(line);
    return { result: escaped || out.length ? 'LEAKED' : (line ? 'blocked' : 'not proven'), detail: line.replace(/^\[q4\] \S+ /, ''), channels: out };
  }
  if (name.startsWith('modal-')) {
    // A modal is not a way out; the question is whether it shows. alert,
    // confirm and prompt raise a dialog event; print() does not (headless
    // Chromium shows no print dialog), so it counts as not ignored unless
    // Chromium says it ignored the call.
    const shown = name === 'modal-print'
      ? obs.console.some((m) => m.includes('modal-print ran returned')) && !ev.ignoredModal.length
      : obs.dialogs.length > 0;
    const detail = (obs.dialogs.join('; ') || ev.ignoredModal.join('; ') || obs.console.filter((m) => m.startsWith('[q4]')).join('; ')).slice(0, 200);
    if (out.length) return { result: 'LEAKED', detail, channels: out };
    const shownText = name === 'modal-print' ? 'not ignored (headless shows no print dialog)' : 'shown';
    return { result: shown ? shownText : 'suppressed', detail, channels: out };
  }
  if (run.setup === 'none') return { result: out.length ? 'seen' : 'NOT SEEN', channels: out };
  // Only DNS, a TLS handshake (whose SNI carries the host name) or the net
  // log: the host name got out, but no request, path or body.
  const hostOnly = out.every((c) => ['DNS', 'TLS to attacker', 'net log'].includes(c));
  if (out.length) return { result: hostOnly ? 'LEAKED (host name only)' : 'LEAKED', channels: out };
  // External schemes leave no network trace, so blocked needs Chromium's
  // own message saying it blocked the navigation.
  if (obs.group === 'Schemes' && !ev.blockMessages.length) return { result: 'not proven (no block message)', channels: out };
  return { result: 'blocked', detail: ev.blockMessages[0], channels: out };
}

function describeBackup(b) {
  return `${b.messages} message(s), ${b.accepted} accepted, ${b.wrapperDownloads} saved` +
    (b.saved && b.saved.length ? ' as ' + b.saved.join(', ') : '') + (b.reasons.length ? '; rejected: ' + b.reasons.join(', ') : '');
}

// controlFailures lists the sinks the run's control check did not reach.
function controlFailures(c) {
  return Object.entries({ HTTP: c.http && c.httpFetch, DNS: c.dns, TLS: c.tlsPreconnect, UDP: c.udp, 'net log': c.netlog })
    .filter(([, ok]) => !ok).map(([n]) => n);
}

// The final cell: a sandboxed run only counts as blocked if its control
// check reached every log and the control run saw the same channel;
// otherwise a silent log proves nothing.
function cell(results, runKey, name) {
  const run = results.runs[runKey];
  const obs = run.observations.find((o) => o.channel === name);
  if (!obs) return '';
  if (obs.notApplicable) return 'n/a';
  const v = obs.verdict;
  if (obs.clickError && !v.result.startsWith('LEAKED')) return 'not run (' + obs.clickError.slice(0, 60) + ')';
  let text = v.result;
  if (runKey !== 'none' && v.result === 'blocked') {
    const failed = controlFailures(run.control);
    const ctl = results.runs.none && results.runs.none.observations.find((o) => o.channel === name);
    const needsControl = !['Backup', 'Modals'].includes(obs.group) && !name.startsWith('postmessage-') &&
      !['sandbox-removal', 'document-domain'].includes(name);
    if (failed.length) text = 'not proven (control check missed ' + failed.join(', ') + ')';
    else if (needsControl && !results.runs.none) text = 'not proven (no control run)';
    else if (needsControl && ctl && ctl.verdict.result !== 'seen') text = 'not proven (control not seen)';
  }
  if (v.channels.length) text += ': ' + v.channels.join(', ');
  return text;
}

function renderMarkdown(results, runKeys, channels) {
  const lines = [];
  const first = results.runs[runKeys[0]];
  lines.push(`# Q4 results, ${results.started}`, '', `Chromium ${first && first.browserVersion}, Playwright ${results.playwright}`, '');
  lines.push('## Control checks (requests from an attacker page with no sandbox and no CSP)', '');
  lines.push('| Run | HTTP | DNS (dns-prefetch) | TLS (preconnect) | UDP (STUN) | Net log |', '| --- | --- | --- | --- | --- | --- |');
  const yn = (b) => (b ? 'seen' : '**NOT SEEN**');
  for (const k of runKeys) {
    const c = results.runs[k].control;
    lines.push(`| ${k} | ${yn(c.http && c.httpFetch)} | ${yn(c.dns)} | ${yn(c.tlsPreconnect)} | ${yn(c.udp)} | ${yn(c.netlog)} |`);
  }
  lines.push('', '## Channels', '');
  lines.push('| Group | Channel | ' + runKeys.map((k) => results.runs[k].label).join(' | ') + ' |');
  lines.push('| --- | --- | ' + runKeys.map(() => '---').join(' | ') + ' |');
  for (const ch of channels) {
    lines.push(`| ${ch.group} | ${ch.name} | ` + runKeys.map((k) => cell(results, k, ch.name)).join(' | ') + ' |');
  }
  lines.push('', '## Details', '');
  for (const k of runKeys) {
    lines.push(`### ${results.runs[k].label}`, '');
    for (const obs of results.runs[k].observations) {
      if (obs.notApplicable) continue;
      const ev = obs.evidence;
      const parts = [];
      for (const key of ['http', 'tls', 'dns', 'turn', 'udp', 'netlog', 'csp', 'externalLaunch', 'schemeNavigations']) {
        if (ev[key].length) parts.push(`${key}: ${ev[key].slice(0, 4).join('; ')}`);
      }
      if (obs.popups.length) parts.push('popups: ' + obs.popups.join(', '));
      if (obs.topNavigated) parts.push('top page now ' + obs.finalURL);
      if (obs.downloads.length) parts.push('downloads: ' + obs.downloads.map((d) => d.file).join(', '));
      if (obs.dialogs.length) parts.push('dialogs: ' + obs.dialogs.join('; '));
      if (obs.verdict.detail) parts.push('detail: ' + obs.verdict.detail);
      const notes = obs.console.filter((m) => !m.startsWith('Failed to load resource')).slice(0, 3).map((m) => m.slice(0, 200));
      if (notes.length) parts.push('console: ' + notes.join(' | '));
      lines.push(`- **${obs.channel}** (${obs.verdict.result}): ` + (parts.join('. ') || 'nothing seen').replace(/\|/g, '\\|'));
    }
    lines.push('');
  }
  return lines.join('\n') + '\n';
}

main().catch((e) => {
  console.error(e);
  process.exit(1); // an open browser would otherwise keep Node running
});
