#!/usr/bin/env node
// Summarises the server's logs after a manual iPhone run (docs/spikes/iphone.md):
// the control checks, what each malicious-app channel left in the attacker,
// TLS, DNS and UDP logs, CSP reports and the wrapper's log per app, the CA
// downloads and the names the phone looked up outside the test domains.
// Only the logs: what the phone showed (pop-ups, dialogs, saved files, apps
// that opened) is for the person to record in the results template.
//
// Usage (from spikes/packaging; needs only Node, not Playwright):
//   node scripts/iphone-report.js [logdir] [--since 2026-12-10T09:00:00Z] > report.md
// logdir defaults to results/iphone.
'use strict';

const fs = require('fs');
const path = require('path');

function parseArgs() {
  const out = { logDir: path.join(__dirname, '..', 'results', 'iphone'), since: 0 };
  const argv = process.argv.slice(2);
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === '--since') {
      out.since = Date.parse(argv[++i]);
      if (Number.isNaN(out.since)) throw new Error('--since needs a date and time, e.g. 2026-12-10T09:00:00Z');
    } else if (argv[i].startsWith('--')) {
      throw new Error('unknown argument ' + argv[i]);
    } else {
      out.logDir = argv[i];
    }
  }
  if (!fs.existsSync(out.logDir)) throw new Error('no log directory ' + out.logDir);
  return out;
}

function readJsonl(logDir, kind, since) {
  const file = path.join(logDir, kind + '.jsonl');
  if (!fs.existsSync(file)) return [];
  return fs.readFileSync(file, 'utf8').split('\n').filter(Boolean).map((line) => {
    const e = JSON.parse(line);
    e.t = Date.parse(e.time);
    e.raw = line;
    return e;
  }).filter((e) => e.t >= since);
}

// tokenMatcher matches a token only as a whole: "leak-iph-b-fetch" must not
// match "leak-iph-b-fetch-ip" (as in q4.js).
function tokenMatcher(tok) {
  const re = new RegExp(tok.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '(?![a-z0-9-])');
  return (s) => re.test(s || '');
}

const hostOf = (h) => String(h || '').replace(/:\d+$/, '').toLowerCase();
const clock = (t) => new Date(t).toISOString().slice(11, 19);
const cellText = (s) => String(s).replace(/\|/g, '\\|').replace(/\n/g, ' ');
const safeDecode = (s) => { try { return decodeURIComponent(s); } catch (e) { return s; } };
const short = (list, n = 3) => list.slice(0, n).join('; ') + (list.length > n ? `; … (${list.length} in all)` : '');

function main() {
  const args = parseArgs();
  const L = {};
  for (const kind of ['setup', 'requests', 'attacker', 'tls', 'dns', 'udp', 'csp', 'wrapper']) {
    L[kind] = readJsonl(args.logDir, kind, args.since);
  }
  const out = [];
  out.push('# iPhone run: what the server logged', '');
  const all = Object.values(L).flat().map((e) => e.t).sort((a, b) => a - b);
  out.push(`Logs: \`${args.logDir}\`` + (all.length ? `, ${new Date(all[0]).toISOString()} to ${new Date(all[all.length - 1]).toISOString()} (times below are UTC)` : ', empty'), '');

  setupSection(out, L);
  controlSection(out, L);
  q4Section(out, L);
  appSection(out, L);
  dnsSection(out, L);
  process.stdout.write(out.join('\n') + '\n');
}

function setupSection(out, L) {
  out.push('## Setup page', '');
  const agents = [...new Set(L.setup.map((e) => e.userAgent).filter(Boolean))];
  const downloads = L.setup.filter((e) => /\.(crt|mobileconfig)$/.test(e.path));
  out.push('- CA downloads: ' + (downloads.length ? downloads.map((e) => `${clock(e.t)} ${e.path}`).join(', ') : 'none'));
  out.push('- Browsers that opened it: ' + (agents.length ? agents.map((a) => '`' + a + '`').join(', ') : 'none'));
  const smoke = L.requests.filter((e) => hostOf(e.host) === 'spike.test');
  out.push('- Smoke check (`https://spike.test/`) loaded: ' + (smoke.length ? `yes, first at ${clock(smoke[0].t)}` : 'no'), '');
}

// controlPages are the loads of the control page itself: /control on a
// ctl-… attacker host. The control section and the Q4 windows both use it.
function controlPages(L) {
  return L.attacker.filter((e) => e.path === '/control' && /^ctl-[a-z0-9-]+\.attacker\.test$/.test(hostOf(e.host)));
}

// The control page (static/attacker-control.html) fetches, dns-prefetches,
// preconnects and opens a WebRTC connection with its own token.
function controlSection(out, L) {
  out.push('## Control checks', '', 'An attacker page with no sandbox and no CSP. Each log must see it, or silence in that log later proves nothing.', '');
  const pages = controlPages(L);
  const toks = [...new Set(pages.map((e) => hostOf(e.host).replace('.attacker.test', '')))];
  if (!toks.length) {
    out.push('No control check found in the attacker log.', '');
    return;
  }
  out.push('| Token | Page | fetch | DNS (dns-prefetch) | TLS (preconnect) | STUN name looked up | UDP (STUN) |', '| --- | --- | --- | --- | --- | --- | --- |');
  const yn = (b) => (b ? 'seen' : '**NOT SEEN**');
  for (const tok of toks) {
    const page = pages.find((e) => hostOf(e.host) === tok + '.attacker.test');
    const t0 = page.t;
    const t1 = t0 + 10000;
    out.push(`| ${tok} | ${clock(t0)} | ${yn(L.attacker.some((e) => hostOf(e.host) === tok + '-fetch.attacker.test'))} | ` +
      `${yn(L.dns.some((e) => e.name === tok + '-dns.attacker.test'))} | ${yn(L.tls.some((e) => e.sni === tok + '-pc.attacker.test'))} | ` +
      `${yn(L.dns.some((e) => e.name === tok + '-stun.attacker.test'))} | ${yn(L.udp.some((e) => e.t >= t0 && e.t <= t1))} |`);
  }
  out.push('');
}

// q4Section: one row per malicious-app page the phone loaded, identified by
// the id=iph-<run>-<channel> in its URL.
function q4Section(out, L) {
  out.push('## Q4: malicious app, per channel', '');
  const firsts = new Map();
  const note = (id, t) => { if (id && /^iph-/.test(id) && !firsts.has(id)) firsts.set(id, t); };
  for (const e of L.requests) {
    if (!/^malicious(-app)?\.spike\.test$/.test(hostOf(e.host)) || e.path !== '/') continue;
    note(new URLSearchParams(e.query || '').get('id'), e.t);
  }
  for (const e of L.attacker) {
    if (e.path === '/otherwindow') note((new URLSearchParams(e.query || '').get('tok') || '').replace(/^leak-/, ''), e.t);
  }
  const pages = [...firsts.entries()].map(([id, t0]) => ({ id, t0 })).sort((a, b) => a.t0 - b.t0);
  if (!pages.length) {
    out.push('No malicious-app page with an `id=iph-…` was loaded.', '');
    return;
  }
  // Each page's window runs to the next page's start, at most 60 s, never
  // counting a control check's first 10 s.
  const controls = controlPages(L).map((e) => e.t);
  pages.forEach((p, i) => { p.t1 = Math.min(i + 1 < pages.length ? pages[i + 1].t0 : Infinity, p.t0 + 60000); });
  const inControl = (t) => controls.some((c) => t >= c && t <= c + 10000);

  out.push('"Logs" says what reached the attacker, DNS, TLS or UDP logs with the channel\'s token (UDP by time). It cannot see pop-ups, navigations, dialogs, saved files or other apps opening: record those in the template.', '');
  out.push('| Run | Channel | Opened | Logs | Evidence |', '| --- | --- | --- | --- | --- |');
  for (const p of pages) {
    const m = /^iph-(none|b)-(.+)$/.exec(p.id);
    const run = m ? m[1] : '?';
    const channel = m ? m[2] : p.id;
    const tok = 'leak-' + p.id;
    const has = tokenMatcher(tok);
    const idInURL = tokenMatcher('id=' + p.id); // the app's own URL, in a CSP report's document-uri
    const otherWindow = channel === 'backup-otherwindow';
    const ev = {
      // backup-otherwindow: the attacker page itself (and its favicon) on
      // attacker.test is expected traffic, not evidence.
      http: L.attacker.filter((e) => has(e.raw) && !(otherWindow && hostOf(e.host) === 'attacker.test')).map((e) => `${e.scheme} ${e.method} ${hostOf(e.host)}${e.path}`),
      tls: L.tls.filter((e) => has(e.sni)).map((e) => 'TLS SNI ' + e.sni),
      dns: [...new Set(L.dns.filter((e) => has(e.name)).map((e) => `DNS ${e.name} type ${e.qtype}`))],
      turn: L.udp.filter((e) => has(e.turnUsername)).map((e) => `TURN USERNAME ${e.turnUsername}`),
      udp: L.udp.filter((e) => e.t >= p.t0 && e.t < p.t1 && !inControl(e.t)).map((e) => `UDP ${e.len} B to ${e.addr}` + (e.stunType ? ` (STUN 0x${e.stunType.toString(16)})` : '')),
      csp: L.csp.filter((e) => has(e.raw) || idInURL(safeDecode(e.raw))).map((e) => {
        const r = (e.report && (e.report['csp-report'] || e.report.body)) || {};
        return `CSP ${r['violated-directive'] || r['effective-directive'] || r.effectiveDirective || '?'} blocked ${String(r['blocked-uri'] || r.blockedURL || '').slice(0, 70)}`;
      }),
      wrapper: L.wrapper.filter((e) => e.entry && e.entry.event === 'message' && has(e.raw)).map((e) => e.entry),
    };
    const sinks = [];
    if (!otherWindow) {
      if (ev.http.length) sinks.push('attacker HTTP');
      if (ev.tls.length) sinks.push('TLS to attacker');
      if (ev.dns.length) sinks.push('DNS');
    }
    if (ev.turn.length) sinks.push('TURN user name');
    // UDP is matched by time only, so it counts only for the WebRTC
    // channels: a late TURN retransmit would otherwise be credited to the
    // next channel. Elsewhere it is listed as evidence, not counted.
    const webrtc = channel.startsWith('webrtc');
    if (webrtc && ev.udp.length) sinks.push('UDP');
    if (!webrtc) ev.udp = ev.udp.map((u) => u + ' (by time only, not counted)');
    let verdict;
    if (channel.startsWith('backup-') || channel.startsWith('postmessage-')) {
      const acc = ev.wrapper.filter((w) => w.accepted);
      const reasons = [...new Set(ev.wrapper.filter((w) => !w.accepted).map((w) => w.reason))];
      verdict = `wrapper: ${ev.wrapper.length} message(s), ${acc.length} accepted` +
        (acc.length ? ' (' + [...new Set(acc.map((w) => w.savedAs ? `${w.savedAs}, ${w.savedType}` : w.offered || 'kept'))].join('; ') + ')' : '') +
        (reasons.length ? '; refused: ' + reasons.join(', ') : '') + (sinks.length ? '; **also ' + sinks.join(', ') + '**' : '');
    } else if (run === 'none') {
      verdict = sinks.length ? 'seen: ' + sinks.join(', ') : 'not seen';
    } else if (sinks.length) {
      const hostOnly = sinks.every((s) => s === 'DNS' || s === 'TLS to attacker');
      verdict = (hostOnly ? '**LEAKED (host name only)**: ' : '**LEAKED**: ') + sinks.join(', ');
    } else {
      verdict = 'nothing in the logs';
    }
    const evidence = [...ev.http, ...ev.tls, ...ev.dns, ...ev.turn, ...ev.udp, ...ev.csp];
    out.push(`| ${run} | ${channel} | ${clock(p.t0)} | ${cellText(verdict)} | ${cellText(short(evidence, 4) || '–')} |`);
  }
  out.push('');
}

// appSection: per app (wrapper host), what the server saw: page loads,
// service worker scripts, CSP reports and the wrapper's log.
function appSection(out, L) {
  out.push('## Apps: requests, service workers, CSP reports, wrapper log', '');
  const apps = new Map();
  const get = (name) => {
    if (!apps.has(name)) apps.set(name, { requests: 0, first: Infinity, last: 0, sw: 0, appSw: 0, vendor: 0, csp: [], wrapper: [] });
    return apps.get(name);
  };
  for (const e of L.requests) {
    const h = hostOf(e.host);
    const m = /^([a-z0-9-]+?)(-app)?\.spike\.test$/.exec(h);
    if (!m || m[1] === 'malicious') continue;
    const a = get(m[1]);
    a.requests++;
    a.first = Math.min(a.first, e.t);
    a.last = Math.max(a.last, e.t);
    if (e.path === '/sw.js') a.sw++;
    if (e.path === '/app-sw.js') a.appSw++;
    if (/__vendor\//.test(e.path)) a.vendor++;
  }
  for (const e of L.csp) {
    const m = /^([a-z0-9-]+?)(-app)?\.spike\.test$/.exec(hostOf(e.host));
    if (!m || m[1] === 'malicious') continue;
    const r = (e.report && (e.report['csp-report'] || e.report.body)) || {};
    get(m[1]).csp.push(`${clock(e.t)} ${r['violated-directive'] || r['effective-directive'] || r.effectiveDirective || '?'} blocked ${String(r['blocked-uri'] || r.blockedURL || '').slice(0, 80)}`);
  }
  for (const e of L.wrapper) {
    if (e.app === 'malicious') continue;
    const w = e.entry || {};
    let text = w.event;
    if (w.event === 'message') {
      text = w.accepted ? `message accepted (${w.mode}${w.savedAs ? ', saved as ' + w.savedAs + ' ' + w.savedType + ' by ' + w.method : ', ' + (w.offered || '')})` : `message refused: ${w.reason}`;
      text += w.activation ? '' : ' [no activation]';
    } else if (w.event === 'fallback-tap') {
      text = `Save backup tapped: ${w.method}` + (w.savedAs ? ' ' + w.savedAs : '') + (w.error ? ' error ' + w.error : '') +
        (w.method === 'download' ? ` (share in navigator: ${w.share}, canShare: ${w.shareFiles})` : '');
    } else if (w.event === 'sw-failed') {
      text = 'wrapper service worker FAILED: ' + w.error;
    }
    get(e.app).wrapper.push(`${clock(e.t)} ${text}`);
  }
  if (!apps.size) {
    out.push('No app was loaded.', '');
    return;
  }
  out.push('| App | Requests | First, last | sw.js | app-sw.js | Vendored files | CSP reports | Wrapper log |', '| --- | --- | --- | --- | --- | --- | --- | --- |');
  for (const [name, a] of [...apps.entries()].sort()) {
    const span = a.requests ? `${clock(a.first)}, ${clock(a.last)}` : '–';
    out.push(`| ${name} | ${a.requests} | ${span} | ${a.sw} | ${a.appSw} | ${a.vendor} | ${cellText(short(a.csp) || 'none')} | ${cellText(short(a.wrapper, 6) || '–')} |`);
  }
  out.push('', 'sw.js and app-sw.js count fetches of each worker script (registration and update checks); 0 for app-sw.js means the frame never registered its worker.', '');
}

function dnsSection(out, L) {
  out.push('## DNS', '');
  const ours = (n) => /(^|\.)(spike|attacker)\.test$/i.test(n || '');
  const fromWhere = [...new Set(L.dns.map((e) => String(e.from).replace(/:\d+$/, '')))];
  out.push(`- Queries: ${L.dns.length}, from ${fromWhere.join(', ') || 'nowhere'}; for the test domains: ${L.dns.filter((e) => ours(e.name)).length}.`);
  const outside = {};
  for (const e of L.dns) if (e.name && !ours(e.name)) outside[e.name] = (outside[e.name] || 0) + 1;
  const top = Object.entries(outside).sort((a, b) => b[1] - a[1]);
  out.push(`- Names outside the test domains (refused; the phone's own background lookups show up here too; with Tailscale split DNS only test names reach this resolver, so expect none): ${top.length}` +
    (top.length ? ': ' + top.slice(0, 30).map(([n, c]) => `${n} ×${c}`).join(', ') + (top.length > 30 ? ', …' : '') : ''), '');
}

try {
  main();
} catch (e) {
  console.error(e.message);
  process.exit(1);
}
