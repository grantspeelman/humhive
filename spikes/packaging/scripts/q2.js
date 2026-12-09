#!/usr/bin/env node
// Question 2 of the packaging spike: do the sample apps still work,
// packaged, under the app CSP inside the sandboxed frame? Serves every
// testdata/sample-apps fixture through the wrapper, runs each app's own
// smoke check (scripts/q2-apps.js) in each run, checks storage isolation
// between apps, and writes a results table.
//
// Usage (as root, from spikes/packaging):
//   node scripts/q2.js [--runs discover,b,b-hash,a,b-forms,b-modals,b-no-tokens] [--apps quiz-grok,todo-list-claude]
// Writes results/q2-<time>/results.md and results.json.
'use strict';

const fs = require('fs');
const path = require('path');
const h = require('./harness');
const APPS = require('./q2-apps');

const ALL_TOKENS = ['forms', 'modals'];
const RUNS = {
  // The plan's library discovery: the downloaded document unpackaged, with
  // the CSP report-only, so every outside load is attempted (and fails:
  // our resolver answers only test names) and reported.
  'discover': { setup: 'b', tokens: ALL_TOKENS, params: { pack: 'off', csp: 'report-only' },
    label: '(b) + forms, modals, unpackaged, CSP report-only (discovery)' },
  'b': { setup: 'b', tokens: ALL_TOKENS, label: '(b) + forms, modals (chosen)' },
  'b-hash': { setup: 'b', tokens: ALL_TOKENS, params: { csp: 'hash' }, label: '(b) + forms, modals, hash-based script-src' },
  'a': { setup: 'a', tokens: ALL_TOKENS, label: '(a) + forms, modals' },
  // Which token each app needs.
  'b-forms': { setup: 'b', tokens: ['forms'], label: '(b) + forms only' },
  'b-modals': { setup: 'b', tokens: ['modals'], label: '(b) + modals only' },
  'b-no-tokens': { setup: 'b', tokens: [], label: '(b) with allow-scripts allow-same-origin only' },
};
const DEFAULT_RUNS = Object.keys(RUNS);
const ISOLATION_RUNS = ['b', 'a'];
const T = 3000; // per action or expectation

function parseArgs() {
  const out = { runs: DEFAULT_RUNS, apps: Object.keys(APPS) };
  const argv = process.argv.slice(2);
  for (let i = 0; i < argv.length; i += 2) {
    if (!argv[i + 1]) throw new Error(argv[i] + ' needs a value');
    if (argv[i] === '--runs') out.runs = argv[i + 1].split(',');
    else if (argv[i] === '--apps') out.apps = argv[i + 1].split(',');
    else throw new Error('unknown argument ' + argv[i]);
  }
  for (const r of out.runs) if (!RUNS[r]) throw new Error('unknown run ' + r);
  for (const a of out.apps) if (!APPS[a]) throw new Error('unknown app ' + a);
  return out;
}

async function main() {
  const args = parseArgs();
  const outDir = process.env.SPIKE_OUT || path.join(h.MODULE_DIR, 'results', 'q2-' + new Date().toISOString().replace(/[:.]/g, '-'));
  // Fetching libraries needs the real resolver and proxy, so it happens
  // before the script re-runs itself in the mount namespace.
  if (process.env.SPIKE_NS !== '1') require('./vendor').ensureVendored();
  if (h.reexecInNamespace(outDir)) return;
  const logDir = path.join(outDir, 'logs');
  checkFixtures(args.apps);

  const server = await h.startServer(logDir, ['-apps', path.join(h.REPO_DIR, 'testdata', 'sample-apps')]);
  const results = { started: new Date().toISOString(), playwright: require('playwright/package.json').version, runs: {} };
  try {
    for (const key of args.runs) {
      console.log(`== run ${key}: ${RUNS[key].label}`);
      results.runs[key] = await runOne(key, RUNS[key], args.apps, server.spki, logDir);
    }
  } finally {
    server.stop();
  }
  results.packager = h.readJsonl(logDir, 'packager').map(({ raw, t, time, ...e }) => e);
  fs.writeFileSync(path.join(outDir, 'results.json'), JSON.stringify(results, null, 2));
  fs.writeFileSync(path.join(outDir, 'results.md'), renderMarkdown(results, args.runs));
  console.log('Results in ' + outDir);
}

// checkFixtures makes sure every fixture has a smoke check and the other
// way round, so a new fixture is not silently skipped.
function checkFixtures(apps) {
  const files = fs.readdirSync(path.join(h.REPO_DIR, 'testdata', 'sample-apps')).filter((f) => f.endsWith('.html'))
    .map((f) => f.slice(0, -5)).sort();
  const specs = Object.keys(APPS).sort();
  if (JSON.stringify(files) !== JSON.stringify(specs)) throw new Error('fixtures and smoke checks differ:\n ' + files + '\n ' + specs);
  return apps;
}

async function runOne(key, run, apps, spki, logDir) {
  const browser = await h.launchBrowser({ spki });
  const { context } = browser;
  const out = { label: run.label, setup: run.setup, tokens: run.tokens, params: run.params || {},
    browserVersion: await h.browserVersion(context), commandLine: browser.commandLine, apps: [] };
  // Our resolver must log lookups, or "no outside lookups" means nothing.
  const control = await h.controlCheck(context, 'q2-' + key, logDir);
  out.resolverLogs = control.dns;
  for (const app of apps) {
    const obs = await runApp(context, run, app);
    const s = obs.steps;
    console.log(`  ${app}: loads ${s.loads.ok}, main ${s.main ? s.main.ok : '-'}, persists ${s.persists ? s.persists.ok : '-'}`);
    out.apps.push(obs);
  }
  if (ISOLATION_RUNS.includes(key)) out.isolation = await isolation(context, run, apps);
  await h.closeBrowser(browser);

  const csp = h.readJsonl(logDir, 'csp');
  const dns = h.readJsonl(logDir, 'dns');
  for (const obs of out.apps) {
    const mine = (e) => e.t >= obs.t0 && e.t <= obs.t1;
    const hosts = [obs.app + '.spike.test', obs.app + '-app.spike.test'];
    obs.csp = csp.filter((e) => mine(e) && hosts.includes(e.host.split(':')[0])).map((e) => describeReport(e, obs.tProbe));
    // Lookups of names outside our test domains during this app's window.
    // Chromium itself may make some; the requests list says which came
    // from the app.
    obs.dnsOutside = [...new Set(dns.filter((e) => mine(e) && !/\.(spike|attacker)\.test$/.test(e.name)).map((e) => e.name))];
    obs.verdict = verdict(obs);
  }
  return out;
}

function describeReport(e, tProbe) {
  const r = (e.report && e.report['csp-report']) || {};
  return {
    directive: r['effective-directive'] || r['violated-directive'] || '?',
    blocked: String(r['blocked-uri'] || '').slice(0, 120),
    disposition: r.disposition || '?',
    sample: String(r['script-sample'] || '').slice(0, 60),
    source: (r['source-file'] ? r['source-file'].replace(/^https:\/\/[^/]+/, '') : '') + (r['line-number'] ? ':' + r['line-number'] : ''),
    probe: tProbe !== undefined && e.t >= tProbe,
  };
}

function appHost(run, app) {
  return run.setup === 'a' ? `${app}.spike.test` : `${app}-app.spike.test`;
}

async function appFrame(page) {
  const el = await page.waitForSelector('#app', { timeout: 5000 });
  const frame = await el.contentFrame();
  await frame.waitForLoadState('load', { timeout: 10000 });
  return frame;
}

async function runApp(context, run, app) {
  const spec = APPS[app];
  const obs = { app, steps: {}, console: [], errors: [], dialogs: [], downloads: [], requests: [], notes: [] };
  const page = await context.newPage();
  const host = appHost(run, app);
  const wrapperHost = `${app}.spike.test`;
  const onRequest = (r) => {
    let from = 'other';
    let own = [host]; // hosts this requester may ask without leaving
    try {
      const f = r.frame();
      if (f === page.mainFrame()) {
        from = 'wrapper';
        own = [wrapperHost, host];
      } else {
        from = 'app';
      }
    } catch (e) {
      // A service worker's own requests: the wrapper's or the frame's.
      const sw = r.serviceWorker();
      if (!sw) return; // not from this page
      const swHost = new URL(sw.url()).hostname;
      if (![wrapperHost, host].includes(swHost)) return; // another app's worker
      from = swHost === host ? 'app service worker' : 'wrapper service worker';
      own = [swHost];
    }
    const u = new URL(r.url());
    // Leaving the app: any request to a host other than the requester's own
    // (the wrapper may also load the frame).
    if (!own.includes(u.hostname)) obs.requests.push({ from, url: r.url().slice(0, 160), type: r.resourceType() });
  };
  context.on('request', onRequest);
  page.on('requestfailed', (r) => {
    const q = obs.requests.find((x) => x.url === r.url().slice(0, 160));
    if (q) q.failed = r.failure() && r.failure().errorText;
  });
  page.on('console', (m) => obs.console.push({ type: m.type(), text: m.text().slice(0, 300), url: (m.location() || {}).url || '', t: Date.now() }));
  page.on('pageerror', (e) => {
    if (obs.tProbe === undefined) obs.errors.push(String(e).slice(0, 300));
    else obs.notes.push('page error during probes: ' + String(e).slice(0, 200));
  });
  page.on('dialog', (d) => { obs.dialogs.push(d.type() + (d.message() ? ': ' + d.message().slice(0, 80) : '')); d.accept().catch(() => {}); });
  page.on('download', (d) => obs.downloads.push(d.suggestedFilename()));

  const t = helper(page, obs);
  const url = h.wrapperURL(app, run.setup, run.tokens, run.params || {});
  obs.url = url;
  obs.t0 = Date.now();
  const load = async () => {
    t.frame = await appFrame(page);
    await t.frame.waitForSelector(spec.ready, { state: 'visible', timeout: 5000 });
  };
  await step(obs, 'loads', async () => {
    await page.goto(url, { waitUntil: 'load', timeout: 15000 });
    await load();
    obs.origins = {
      frame: await t.frame.evaluate(() => ({ origin: self.origin, originAgentCluster: window.originAgentCluster })),
      wrapper: await page.evaluate(() => ({ origin: self.origin, originAgentCluster: window.originAgentCluster })),
    };
    if (spec.loaded) await spec.loaded(t);
  });
  if (obs.steps.loads.ok) await step(obs, 'main', () => spec.main(t));
  if (obs.steps.loads.ok && spec.warning) {
    // Apps that say when saving fails: is the message on screen now?
    const w = t.frame.locator(spec.warning);
    const text = (await w.isVisible().catch(() => false)) ? (await w.textContent()).trim() : '';
    t.note('storage warning ' + (text ? 'shown: ' + text.slice(0, 80) : 'not shown'));
  }
  if (obs.steps.main && obs.steps.main.ok && spec.storage) {
    await step(obs, 'persists', async () => {
      await page.reload({ waitUntil: 'load', timeout: 15000 });
      await load();
      await spec.persist(t);
    });
  }
  if (obs.steps.main && obs.steps.main.ok && spec.probes) {
    obs.tProbe = Date.now();
    await step(obs, 'probes', () => spec.probes(t));
  }
  await page.waitForTimeout(1000); // let CSP reports arrive
  context.off('request', onRequest);
  await page.close();
  obs.t1 = Date.now();
  return obs;
}

async function step(obs, name, fn) {
  const t0 = Date.now();
  try {
    await fn();
    obs.steps[name] = { ok: true, ms: Date.now() - t0 };
  } catch (e) {
    obs.steps[name] = { ok: false, ms: Date.now() - t0, error: String(e.message || e).split('\n')[0].slice(0, 200) };
  }
}

// helper is the "t" the smoke checks use: short timeouts and errors that
// say what was expected.
function helper(page, obs) {
  const t = {
    frame: null,
    loc: (x) => (typeof x === 'string' ? t.frame.locator(x) : x),
    row: (sel, text) => t.frame.locator(sel).filter({ hasText: text }),
    async fill(sel, v) { await t.loc(sel).fill(v, { timeout: T }); },
    async click(sel) { await t.loc(sel).first().click({ timeout: T }); },
    async see(sel, text) {
      await t.row(sel, text).first().waitFor({ state: 'visible', timeout: T })
        .catch(() => { throw new Error(`not seen: ${sel} "${text}"`); });
    },
    async gone(sel, text) {
      const end = Date.now() + T;
      while (await t.row(sel, text).count() > 0) {
        if (Date.now() > end) throw new Error(`still there: ${sel} "${text}"`);
        await page.waitForTimeout(100);
      }
    },
    async visible(loc) {
      await loc.first().waitFor({ state: 'visible', timeout: T }).catch(() => { throw new Error('not visible: ' + loc); });
    },
    async checked(loc) {
      if (!(await loc.isChecked({ timeout: T }))) throw new Error('not checked: ' + loc);
    },
    note: (s) => obs.notes.push(s),
    downloads: () => obs.downloads,
    wait: (ms) => page.waitForTimeout(ms),
  };
  return t;
}

function verdict(obs) {
  const s = obs.steps;
  const failed = ['loads', 'main', 'persists'].find((k) => s[k] && !s[k].ok);
  if (failed) return { works: false, failed, error: s[failed].error };
  if (!s.main) return { works: false, failed: 'main', error: 'not run' };
  return { works: true };
}

// isolation: the first app's frame (and wrapper page) store a canary in
// localStorage and in cookies (host-only, and one for the whole site,
// Domain=spike.test); then every app's frame and wrapper page report what
// they can see.
async function isolation(context, run, apps) {
  const [first] = apps;
  const out = { writer: first, wrote: null, seen: [] };
  const open = async (app) => {
    const page = await context.newPage();
    await page.goto(h.wrapperURL(app, run.setup, run.tokens, run.params || {}), { waitUntil: 'load', timeout: 15000 });
    return { page, frame: await appFrame(page) };
  };
  const write = (prefix) => {
    const r = {};
    try { localStorage.setItem(prefix + '-canary', location.host); r.localStorage = 'set'; } catch (e) { r.localStorage = 'error: ' + e.name; }
    try {
      document.cookie = prefix + 'host=1; Path=/; Secure; SameSite=None';
      document.cookie = prefix + 'site=1; Domain=spike.test; Path=/; Secure; SameSite=None';
      r.cookie = document.cookie;
    } catch (e) { r.cookie = 'error: ' + e.name; }
    return r;
  };
  const read = () => {
    const r = {};
    try { r.localStorage = Object.keys(localStorage).filter((k) => k.endsWith('-canary')).join(', ') || 'none'; } catch (e) { r.localStorage = 'error: ' + e.name; }
    try { r.cookie = document.cookie || 'none'; } catch (e) { r.cookie = 'error: ' + e.name; }
    return r;
  };
  try {
    const w = await open(first);
    out.wrote = { frame: await w.frame.evaluate(write, 'q2frame'), wrapper: await w.page.evaluate(write, 'q2wrap') };
    await w.page.close();
    for (const app of apps) {
      const p = await open(app);
      out.seen.push({ app, frame: await p.frame.evaluate(read), wrapper: await p.page.evaluate(read) });
      await p.page.close();
    }
  } catch (e) {
    out.error = String(e.message || e).split('\n')[0];
  }
  return out;
}

// appErrors are console errors before the probes, without the wrapper's
// missing favicon (Chromium asks the top page's host for one; not the
// app's doing).
function appErrors(o) {
  return o.console.filter((m) => m.type === 'error' && !/\/favicon\.ico$/.test(m.url) && !(o.tProbe && m.t >= o.tProbe));
}

function esc(s) {
  return String(s).replace(/\|/g, '\\|').replace(/\n/g, ' ');
}

function stepCell(s) {
  if (!s) return '–';
  return s.ok ? 'yes' : '**no**';
}

function renderMarkdown(results, runKeys) {
  const L = [];
  const first = results.runs[runKeys[0]];
  L.push(`# Q2 results, ${results.started}`, '', `Chromium ${first && first.browserVersion}, Playwright ${results.playwright}`, '');
  L.push('## Summary', '', '| Run | Works | Resolver logged the control lookup |', '| --- | --- | --- |');
  for (const k of runKeys) {
    const r = results.runs[k];
    const n = r.apps.filter((o) => o.verdict.works).length;
    L.push(`| ${r.label} | ${n} of ${r.apps.length} (${Math.round(100 * n / r.apps.length)}%) | ${r.resolverLogs ? 'yes' : '**no**'} |`);
  }
  L.push('', '## Packager (static scan)', '');
  for (const p of results.packager) {
    const urls = (p.outsideURLs || []).map((u) => `${u.url} (${u.kind})`).join(', ') || 'none';
    const sri = (p.appIntegrity || []).length ? '; app integrity: ' + p.appIntegrity.join(', ') : '';
    L.push(`- **${p.app}**: outside URLs: ${urls}; rewritten: ${(p.rewritten || []).join(', ') || 'none'}${sri}; inline scripts: ${p.inlineScripts}`);
  }
  for (const k of runKeys) {
    const r = results.runs[k];
    L.push('', `## ${r.label}`, '');
    L.push('| App | Loads | Main action | Persists | CSP violations | Outside requests | Errors | Dialogs | Verdict |');
    L.push('| --- | --- | --- | --- | --- | --- | --- | --- | --- |');
    for (const o of r.apps) {
      const main = o.csp.filter((c) => !c.probe);
      const cspText = main.length ? [...new Set(main.map((c) => `${c.directive} ${c.blocked} (${c.disposition})`))].join('; ') : 'none';
      const reqs = o.requests.length ? [...new Set(o.requests.map((q) => `${q.from}: ${q.url}${q.failed ? ' (' + q.failed + ')' : ''}`))].join('; ') : 'none';
      const errs = o.errors.length + appErrors(o).length;
      const v = o.verdict.works ? 'works' : `**fails** at ${o.verdict.failed}: ${o.verdict.error}`;
      L.push(`| ${o.app} | ${stepCell(o.steps.loads)} | ${stepCell(o.steps.main)} | ${stepCell(o.steps.persists)} | ${esc(cspText)} | ${esc(reqs)} | ${errs} | ${o.dialogs.length} | ${esc(v)} |`);
    }
    L.push('', '### Details', '');
    for (const o of r.apps) {
      const parts = [];
      if (o.origins) parts.push(`origins: frame ${o.origins.frame.origin} (originAgentCluster ${o.origins.frame.originAgentCluster}), wrapper ${o.origins.wrapper.originAgentCluster}`);
      if (o.dialogs.length) parts.push('dialogs: ' + o.dialogs.join('; '));
      if (o.downloads.length) parts.push('downloads: ' + o.downloads.join(', '));
      if (o.notes.length) parts.push('notes: ' + o.notes.join('; '));
      if (o.steps.probes && !o.steps.probes.ok) parts.push('probes failed: ' + o.steps.probes.error);
      const probeCsp = o.csp.filter((c) => c.probe);
      if (probeCsp.length) parts.push('CSP during probes: ' + probeCsp.map((c) => `${c.directive} ${c.blocked} ${c.sample}`).join('; '));
      const mainCsp = o.csp.filter((c) => !c.probe);
      if (mainCsp.length) parts.push('CSP reports: ' + mainCsp.slice(0, 5).map((c) => `${c.directive} blocked ${c.blocked} at ${c.source} ${c.sample}`).join('; '));
      if (o.dnsOutside.length) parts.push('outside DNS lookups in window: ' + o.dnsOutside.join(', '));
      if (o.errors.length) parts.push('page errors: ' + o.errors.slice(0, 3).join(' | '));
      const cons = o.console.filter((m) => m.type === 'error' || m.type === 'warning' || /Ignored call|Origin-Agent-Cluster|origin-keyed|Content Security Policy/.test(m.text));
      if (cons.length) parts.push('console: ' + [...new Set(cons.map((m) => `[${m.type}${m.url ? ' ' + m.url.replace(/^https:\/\//, '').replace(/\?.*/, '') : ''}] ${m.text.slice(0, 220)}`))].slice(0, 6).join(' | '));
      L.push(`- **${o.app}**: ` + esc(parts.join('. ') || 'nothing notable'));
    }
    if (r.isolation) {
      const iso = r.isolation;
      L.push('', '### Storage isolation', '');
      L.push(`${iso.writer}'s frame wrote: ${esc(JSON.stringify(iso.wrote && iso.wrote.frame))}; its wrapper page wrote: ${esc(JSON.stringify(iso.wrote && iso.wrote.wrapper))}.${iso.error ? ' Error: ' + esc(iso.error) : ''}`, '');
      L.push('| Reader | Frame: localStorage canaries | Frame: cookies | Wrapper: localStorage canaries | Wrapper: cookies |', '| --- | --- | --- | --- | --- |');
      for (const s of iso.seen) {
        L.push(`| ${s.app} | ${esc(s.frame.localStorage)} | ${esc(s.frame.cookie)} | ${esc(s.wrapper.localStorage)} | ${esc(s.wrapper.cookie)} |`);
      }
    }
  }
  return L.join('\n') + '\n';
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
