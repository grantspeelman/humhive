#!/usr/bin/env node
// Question 3 of the packaging spike: do the injected manifest and service
// workers work through the wrapper, so an app installs and opens offline
// after one online visit? Serves every testdata/sample-apps fixture through
// the wrapper and, per app:
//
//   1. online: opens the wrapper once, waits for both service workers,
//      checks the manifest and installability (CDP), the icons, which
//      service worker controls the wrapper and the frame and what each has
//      cached, that connect-src 'self' lets the frame fetch its own origin,
//      runs the app's smoke check (scripts/q2-apps.js), installs the app
//      (CDP PWA.install) and opens it standalone (PWA.launch);
//   2. offline, emulated: context.setOffline(true), then opens start_url in
//      a new page and checks the app's saved data, a reload and the whole
//      smoke check again;
//   3. offline, host gone: closes Chromium, stops the server (and with it
//      the DNS resolver), starts Chromium again on the same profile and
//      launches the installed app (PWA.launch), with the same checks;
//   4. runs "hang" and "hang-timeout": the host answers TCP but never TLS,
//      as a stand-in for a host that is asleep, and times how long the app
//      takes to open, with the service workers as they are and with a
//      3-second network timeout.
//
// Usage (as root, from spikes/packaging):
//   node scripts/q3.js [--runs b,a,hang,hang-timeout] [--apps quiz-grok,todo-list-claude]
// Writes results/q3-<time>/results.md and results.json.
'use strict';

const fs = require('fs');
const https = require('https');
const net = require('net');
const path = require('path');
const h = require('./harness');
const APPS = require('./q2-apps');

const CHOSEN_TOKENS = ['forms', 'modals'];
const RUNS = {
  // The chosen setup and tokens, with the adopted hash-based script-src.
  'b': { setup: 'b', tokens: CHOSEN_TOKENS, params: { csp: 'hash' }, label: '(b) + forms, modals, hash-based script-src (chosen)' },
  // Control only: the plan expects no service worker to control the
  // opaque-origin frame, so the app cannot open offline. Two apps: one that
  // needs no storage (a quiz) and the one with a vendored library.
  'a': { setup: 'a', tokens: CHOSEN_TOKENS, params: { csp: 'hash' }, label: '(a) + forms, modals, hash-based script-src (control)',
    apps: ['quiz-claude', 'budget-tracker-grok'] },
  // A host that accepts connections but never answers, for one app: the
  // service workers as they are (network first, cache when the fetch
  // fails), and with a 3-second network timeout.
  'hang': { setup: 'b', tokens: CHOSEN_TOKENS, params: { csp: 'hash' }, hang: true,
    label: '(b), host accepts TCP but never answers TLS', apps: ['budget-tracker-grok'] },
  'hang-timeout': { setup: 'b', tokens: CHOSEN_TOKENS, params: { csp: 'hash', 'sw-timeout': '3000' }, hang: true,
    label: '(b), host accepts TCP but never answers TLS; service workers fall back to the cache after 3 s', apps: ['budget-tracker-grok'] },
};
const DEFAULT_RUNS = ['b', 'a', 'hang', 'hang-timeout'];
const T = 3000; // per action or expectation
const SW_WAIT = 15000;
const HANG_CAP = 180000;

function parseArgs() {
  const out = { runs: DEFAULT_RUNS, apps: null };
  const argv = process.argv.slice(2);
  for (let i = 0; i < argv.length; i += 2) {
    if (!argv[i + 1]) throw new Error(argv[i] + ' needs a value');
    if (argv[i] === '--runs') out.runs = argv[i + 1].split(',');
    else if (argv[i] === '--apps') out.apps = argv[i + 1].split(',');
    else throw new Error('unknown argument ' + argv[i]);
  }
  for (const r of out.runs) if (!RUNS[r]) throw new Error('unknown run ' + r);
  for (const a of out.apps || []) if (!APPS[a]) throw new Error('unknown app ' + a);
  return out;
}

async function main() {
  const args = parseArgs();
  const outDir = process.env.SPIKE_OUT || path.join(h.MODULE_DIR, 'results', 'q3-' + new Date().toISOString().replace(/[:.]/g, '-'));
  if (process.env.SPIKE_NS !== '1') require('./vendor').ensureVendored();
  if (h.reexecInNamespace(outDir)) return;
  checkFixtures();
  const results = { started: new Date().toISOString(), playwright: require('playwright/package.json').version, runs: {} };
  for (const key of args.runs) {
    const run = RUNS[key];
    // --apps replaces every run's list; a run's own list is its default.
    const apps = args.apps || run.apps || Object.keys(APPS);
    console.log(`== run ${key}: ${run.label}`);
    const logDir = path.join(outDir, 'logs-' + key);
    results.runs[key] = run.hang ? await runHang(run, apps, logDir) : await runOne(key, run, apps, logDir);
  }
  fs.writeFileSync(path.join(outDir, 'results.json'), JSON.stringify(results, null, 2));
  fs.writeFileSync(path.join(outDir, 'results.md'), renderMarkdown(results));
  console.log('Results in ' + outDir);
}

function checkFixtures() {
  const files = fs.readdirSync(path.join(h.REPO_DIR, 'testdata', 'sample-apps')).filter((f) => f.endsWith('.html'))
    .map((f) => f.slice(0, -5)).sort();
  const specs = Object.keys(APPS).sort();
  if (JSON.stringify(files) !== JSON.stringify(specs)) throw new Error('fixtures and smoke checks differ:\n ' + files + '\n ' + specs);
}

function startApps(logDir) {
  return h.startServer(logDir, ['-apps', path.join(h.REPO_DIR, 'testdata', 'sample-apps')]);
}

async function stopServer(server) {
  const exited = new Promise((resolve) => server.proc.once('exit', resolve));
  server.stop();
  await exited;
}

async function runOne(key, run, apps, logDir) {
  const out = { label: run.label, setup: run.setup, tokens: run.tokens, params: run.params, apps: {} };
  let server = await startApps(logDir);
  let browser = await h.launchBrowser({ spki: server.spki });
  const { spki } = server;
  try {
    out.browserVersion = await h.browserVersion(browser.context);
    out.commandLine = browser.commandLine;

    // 1. Online: one visit per app.
    for (const app of apps) {
      const o = { app, online: await onlineVisit(browser.context, run, app) };
      out.apps[app] = o;
      console.log(`  online ${app}: loads ${ok(o.online.steps.loads)}, main ${ok(o.online.steps.main)}, wrapper sw ${!!o.online.wrapperSW.controller}, frame sw ${o.online.frameSW.controller || o.online.frameSW.error || '-'}`);
    }

    // 2. Offline, emulated by Chromium.
    out.offlineEmulated = { t0: Date.now() };
    await browser.context.setOffline(true);
    for (const app of apps) {
      const o = out.apps[app];
      o.emulated = await offlineVisit(browser.context, run, app, o.online.startURL, 'goto', o.online.marker);
      console.log(`  emulated ${app}: ${summary(o.emulated)}`);
    }
    await browser.context.setOffline(false);
    out.offlineEmulated.t1 = Date.now();
    // Anything that reached the server while Chromium was "offline" means
    // the emulation did not cover it.
    out.offlineEmulated.serverRequests = h.readJsonl(logDir, 'requests')
      .filter((e) => e.t >= out.offlineEmulated.t0 && e.t <= out.offlineEmulated.t1)
      .map((e) => `${e.method} ${e.host}${e.path}`);

    // 3. Offline, host gone: a fresh Chromium on the same profile, with
    // the server and its resolver stopped.
    await h.closeBrowser(browser, { keepProfile: true });
    await stopServer(server);
    server = null;
    browser = await h.launchBrowser({ spki, userDataDir: browser.userDataDir });
    out.hostGone = { reachable: await reachable() };
    for (const app of apps) {
      const o = out.apps[app];
      o.hostGone = await offlineVisit(browser.context, run, app, o.online.startURL, o.online.install && o.online.install.launched ? 'launch' : 'goto', o.online.marker);
      console.log(`  host gone ${app}: ${summary(o.hostGone)}`);
    }
  } finally {
    await h.closeBrowser(browser);
    if (server) await stopServer(server);
  }
  for (const o of Object.values(out.apps)) o.verdict = verdict(o);
  const csp = h.readJsonl(logDir, 'csp');
  for (const o of Object.values(out.apps)) {
    o.online.csp = csp.filter((e) => e.t >= o.online.t0 && e.t <= o.online.t1).map(describeReport);
  }
  return out;
}

// reachable checks that nothing answers on the server's port any more.
function reachable() {
  return new Promise((resolve) => {
    const s = net.connect(h.HTTPS_PORT, '127.0.0.1');
    s.on('connect', () => { s.destroy(); resolve(true); });
    s.on('error', () => resolve(false));
  });
}

function ok(s) {
  return s ? String(s.ok) : '-';
}

function summary(v) {
  return Object.entries(v.steps).map(([k, s]) => `${k} ${s.ok}`).join(', ') + (v.frameSW ? `, frame sw ${v.frameSW.controller || v.frameSW.error || 'none'}` : '');
}

function describeReport(e) {
  const r = (e.report && e.report['csp-report']) || {};
  return { host: e.host, directive: r['effective-directive'] || r['violated-directive'] || '?', blocked: String(r['blocked-uri'] || '').slice(0, 120) };
}

async function appFrame(page, timeout = 10000) {
  const el = await page.waitForSelector('#app', { timeout: 5000 });
  const frame = await el.contentFrame();
  await frame.waitForLoadState('load', { timeout });
  return frame;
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

// helper is the "t" the smoke checks in q2-apps.js use (as in q2.js).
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
    downloads: () => [],
    wait: (ms) => page.waitForTimeout(ms),
  };
  return t;
}

// watch records what a page does: console errors, page errors, dialogs
// (accepted) and requests, including those of either service worker.
function watch(context, page, obs) {
  obs.console = [];
  obs.errors = [];
  obs.dialogs = 0;
  obs.swRequests = [];
  page.on('console', (m) => { if (m.type() === 'error' || m.type() === 'warning') obs.console.push(`[${m.type()}] ${m.text().slice(0, 200)}`); });
  page.on('pageerror', (e) => obs.errors.push(String(e).slice(0, 200)));
  page.on('dialog', (d) => { obs.dialogs++; d.accept().catch(() => {}); });
  const onRequest = (r) => {
    const sw = r.serviceWorker();
    if (sw) obs.swRequests.push(`${new URL(sw.url()).hostname} -> ${r.url().replace(/^https:\/\//, '').slice(0, 140)}`);
  };
  context.on('request', onRequest);
  return () => context.off('request', onRequest);
}

// swState reports, from inside a document, which service worker controls
// it and what its origin's caches hold.
async function swState(where, wait) {
  try {
    return await where.evaluate(async (waitMs) => {
      const r = {};
      if (waitMs) {
        // Wait for a worker to be active and to control this document
        // (clients.claim), or give up.
        await Promise.race([navigator.serviceWorker.ready, new Promise((res) => setTimeout(res, waitMs))]);
        const end = Date.now() + waitMs;
        while (!navigator.serviceWorker.controller && Date.now() < end) await new Promise((res) => setTimeout(res, 100));
      }
      const c = navigator.serviceWorker.controller;
      r.controller = c ? c.scriptURL.replace(/^https:\/\//, '') : null;
      r.caches = {};
      for (const k of await caches.keys()) {
        r.caches[k] = (await (await caches.open(k)).keys()).map((q) => q.url.replace(/^https:\/\/[^/]+/, ''));
      }
      return r;
    }, wait ? SW_WAIT : 0);
  } catch (e) {
    return { controller: null, error: String(e.message || e).split('\n')[0].replace(/^page\.evaluate: |^frame\.evaluate: /, '').slice(0, 200) };
  }
}

async function onlineVisit(context, run, app) {
  const spec = APPS[app];
  const obs = { steps: {}, notes: [] };
  const page = await context.newPage();
  const unwatch = watch(context, page, obs);
  const t = helper(page, obs);
  const url = h.wrapperURL(app, run.setup, run.tokens, run.params);
  obs.url = url;
  obs.t0 = Date.now();
  await step(obs, 'loads', async () => {
    await page.goto(url, { waitUntil: 'load', timeout: 15000 });
    t.frame = await appFrame(page);
    await t.frame.waitForSelector(spec.ready, { state: 'visible', timeout: 5000 });
  });
  // Both service workers, after this one visit.
  obs.wrapperSW = await swState(page, true);
  obs.frameSW = obs.steps.loads.ok ? await swState(t.frame, run.setup === 'b') : { controller: null, error: 'not loaded' };
  obs.manifest = await manifestChecks(context, page, url);
  obs.startURL = obs.manifest.startURL || url;
  if (obs.steps.loads.ok) obs.connect = await connectChecks(t.frame, app, run.setup);
  if (obs.steps.loads.ok) await step(obs, 'main', () => spec.main(t));
  if (obs.steps.main && obs.steps.main.ok && spec.storage) {
    await step(obs, 'persists', async () => {
      await page.reload({ waitUntil: 'load', timeout: 15000 });
      t.frame = await appFrame(page);
      await t.frame.waitForSelector(spec.ready, { state: 'visible', timeout: 5000 });
      await spec.persist(t);
    });
  }
  // The frame's worker may have cached more by now (network first).
  obs.frameSWAfter = obs.steps.loads.ok && t.frame ? await swState(t.frame, false) : null;
  // A value no app writes, so each offline step can tell the data from
  // this online visit from data its own smoke check saved.
  if (obs.steps.loads.ok && t.frame) {
    const marker = `online-${app}-${Date.now()}`;
    obs.marker = await t.frame.evaluate((m) => {
      try { localStorage.setItem('q3-marker', m); return m; } catch (e) { return null; }
    }, marker).catch(() => null);
  }
  obs.install = await install(context, page, obs.manifest, spec);
  await page.waitForTimeout(500);
  unwatch();
  await page.close();
  obs.t1 = Date.now();
  return obs;
}

// manifestChecks reads the manifest Chromium found and its installability
// errors through CDP, decodes both icons, and opens start_url to check it
// gives the same frame configuration as the page that was visited.
async function manifestChecks(context, page, url) {
  const out = {};
  const cdp = await context.newCDPSession(page);
  try {
    const m = await cdp.send('Page.getAppManifest');
    out.url = m.url;
    out.errors = m.errors;
    out.raw = m.data ? JSON.parse(m.data) : null;
    out.parsed = m.manifest || null;
    out.startURL = m.manifest && m.manifest.startUrl;
    out.installabilityErrors = (await cdp.send('Page.getInstallabilityErrors')).installabilityErrors
      .map((e) => e.errorId + (e.errorArguments && e.errorArguments.length ? ' ' + JSON.stringify(e.errorArguments) : ''));
  } catch (e) {
    out.error = String(e.message || e).split('\n')[0];
  }
  await cdp.detach().catch(() => {});
  out.head = await page.evaluate(() => ({
    title: document.title,
    appleTouchIcon: (document.querySelector('link[rel="apple-touch-icon"]') || {}).href || null,
    themeColor: (document.querySelector('meta[name="theme-color"]') || {}).content || null,
    sandbox: document.getElementById('app').getAttribute('sandbox'),
    frameSrc: document.getElementById('app').src,
  }));
  out.icons = await page.evaluate(async (icons) => {
    const r = [];
    for (const i of icons || []) {
      try {
        const resp = await fetch(i.src);
        const bmp = await createImageBitmap(await resp.blob());
        r.push({ src: i.src, sizes: i.sizes, type: resp.headers.get('content-type'), actual: bmp.width + 'x' + bmp.height });
      } catch (e) {
        r.push({ src: i.src, sizes: i.sizes, error: String(e) });
      }
    }
    return r;
  }, out.raw && out.raw.icons);
  if (out.startURL) {
    // Does start_url give the configuration that was visited?
    const p = await context.newPage();
    try {
      await p.goto(out.startURL, { waitUntil: 'load', timeout: 15000 });
      out.startURLOpens = await p.evaluate(() => ({ sandbox: document.getElementById('app').getAttribute('sandbox'), frameSrc: document.getElementById('app').src }));
      out.startURLSame = out.startURLOpens.sandbox === out.head.sandbox && out.startURLOpens.frameSrc === out.head.frameSrc;
      // What the earlier start_url ("/?setup=b", before the fix) would
      // have opened. Fetched outside Chromium, so no service worker is
      // registered for it.
      const html = await fetchText(new URL('/?setup=' + new URL(url).searchParams.get('setup'), url).href);
      const m = /<iframe[^>]*\ssandbox="([^"]*)"/.exec(html);
      out.oldStartURLSandbox = m ? m[1] : '?';
    } catch (e) {
      out.startURLError = String(e.message || e).split('\n')[0];
    }
    await p.close();
  }
  return out;
}

// fetchText gets a page from the server directly, trusting our CA. The
// mount namespace's resolv.conf sends the lookup to our resolver.
function fetchText(url) {
  const ca = fs.readFileSync(path.join(h.MODULE_DIR, '.state', 'ca.pem'));
  return new Promise((resolve, reject) => {
    https.get(url, { ca }, (res) => {
      let body = '';
      res.setEncoding('utf8');
      res.on('data', (d) => { body += d; });
      res.on('end', () => resolve(body));
    }).on('error', reject);
  });
}

// connectChecks: the frame fetches its own origin (connect-src 'self'
// must allow it) and the wrapper's origin (must be blocked).
async function connectChecks(frame, app, setup) {
  const wrapper = `https://${app}.spike.test:${h.HTTPS_PORT}/__snug/icon-192.png`;
  return frame.evaluate(async (wrapperURL) => {
    const r = { violations: [] };
    document.addEventListener('securitypolicyviolation', (e) => r.violations.push(e.effectiveDirective + ' ' + e.blockedURI));
    try {
      const resp = await fetch(location.href, { cache: 'no-store' });
      const body = await resp.text();
      r.self = resp.status + ', ' + body.length + ' bytes';
    } catch (e) {
      r.self = 'error: ' + e.message;
    }
    try {
      await fetch(wrapperURL, { mode: 'no-cors' });
      r.wrapper = 'allowed';
    } catch (e) {
      r.wrapper = 'blocked: ' + e.message;
    }
    await new Promise((res) => setTimeout(res, 200));
    return r;
  }, wrapper);
}

// install installs the app as Chromium's own install would (CDP
// PWA.install, from the page's manifest), sets it to open in its own
// window (CDP installs it to open in a tab otherwise), launches it and
// checks the launched page.
async function install(context, page, manifest, spec) {
  const out = {};
  const id = manifest.parsed && manifest.parsed.id;
  if (!id) return { error: 'no manifest id' };
  out.manifestId = id;
  const cdp = await context.newCDPSession(page);
  try {
    await cdp.send('PWA.install', { manifestId: id });
    out.installed = true;
    await cdp.send('PWA.getOsAppState', { manifestId: id });
    out.known = true;
    await cdp.send('PWA.changeAppUserSettings', { manifestId: id, displayMode: 'standalone' });
    const launched = await launch(context, page, id, spec);
    Object.assign(out, launched);
  } catch (e) {
    out.error = String(e.message || e).split('\n')[0];
  }
  await cdp.detach().catch(() => {});
  return out;
}

// launch opens the installed app (CDP PWA.launch) and checks the page it
// opened: display mode, title, URL, and that the app renders.
async function launch(context, page, id, spec) {
  const out = {};
  const cdp = await context.newCDPSession(page);
  try {
    const opened = context.waitForEvent('page', { timeout: 15000 });
    opened.catch(() => {}); // awaited below only if PWA.launch succeeds
    await cdp.send('PWA.launch', { manifestId: id });
    const p = await opened;
    await p.waitForLoadState('load', { timeout: 15000 });
    out.launched = true;
    out.page = await p.evaluate(() => ({ url: location.href, title: document.title, standalone: matchMedia('(display-mode: standalone)').matches }));
    try {
      const f = await appFrame(p);
      await f.waitForSelector(spec.ready, { state: 'visible', timeout: 5000 });
      out.renders = true;
    } catch (e) {
      out.renders = false;
      out.renderError = String(e.message || e).split('\n')[0];
    }
    await p.close();
  } catch (e) {
    out.launched = false;
    out.error = String(e.message || e).split('\n')[0];
  }
  await cdp.detach().catch(() => {});
  return out;
}

// offlineVisit opens the app with no server to answer, by start_url in a
// new page ("goto") or by launching the installed app ("launch"), then:
//   opens:    the wrapper and the app render;
//   survives: the marker written during the online visit is still in the
//             frame's localStorage, and the app shows the data saved
//             online (spec.persist);
//   reload:   the page reloads and the app renders again;
//   smoke:    the whole smoke check, from cleared storage: the main
//             action, a reload, and the data is still there. The storage
//             found before it is then put back, so the next offline step
//             again checks the online visit's data, not this step's.
async function offlineVisit(context, run, app, startURL, how, marker) {
  const spec = APPS[app];
  const obs = { how, steps: {}, notes: [] };
  let page;
  if (how === 'launch') {
    const blank = await context.newPage();
    const cdp = await context.newCDPSession(blank);
    const opened = context.waitForEvent('page', { timeout: 15000 });
    opened.catch(() => {}); // awaited below only if PWA.launch succeeds
    try {
      await cdp.send('PWA.launch', { manifestId: new URL('/', startURL).href });
      page = await opened;
      obs.launchedBy = 'PWA.launch';
    } catch (e) {
      obs.notes.push('PWA.launch failed, opened start_url instead: ' + String(e.message || e).split('\n')[0]);
    }
    await cdp.detach().catch(() => {});
    await blank.close();
  }
  if (!page) page = await context.newPage();
  const unwatch = watch(context, page, obs);
  const t = helper(page, obs);
  const open = async (fn) => {
    await fn();
    t.frame = await appFrame(page);
    await t.frame.waitForSelector(spec.ready, { state: 'visible', timeout: 5000 });
  };
  await step(obs, 'opens', () => open(async () => {
    if (how === 'launch' && obs.launchedBy) await page.waitForLoadState('load', { timeout: 15000 });
    else await page.goto(startURL, { waitUntil: 'load', timeout: 15000 });
  }));
  obs.display = await page.evaluate(() => ({ url: location.href, title: document.title, standalone: matchMedia('(display-mode: standalone)').matches, onLine: navigator.onLine }))
    .catch((e) => ({ error: String(e.message || e).split('\n')[0] }));
  obs.wrapperSW = await swState(page, false);
  if (obs.steps.opens.ok) {
    obs.frameSW = await swState(t.frame, false);
    if (spec.loaded) await spec.loaded(t).catch(() => {});
    // The online visit's marker must be there, and (for apps that store
    // data) the app must show what the online smoke check saved.
    await step(obs, 'survives', async () => {
      obs.markerFound = await t.frame.evaluate(() => localStorage.getItem('q3-marker'));
      if (!marker || obs.markerFound !== marker) throw new Error(`marker from the online visit not found (got ${obs.markerFound})`);
      if (spec.storage) await spec.persist(t);
    });
    await step(obs, 'reload', () => open(() => page.reload({ waitUntil: 'load', timeout: 15000 })));
    let saved = null;
    await step(obs, 'smoke', async () => {
      // Kept, and put back after the smoke check, so the next offline step
      // still sees the online visit's data (and marker), not this one's.
      saved = await t.frame.evaluate(() => Object.entries(localStorage));
      await t.frame.evaluate(() => localStorage.clear());
      await open(() => page.reload({ waitUntil: 'load', timeout: 15000 }));
      await spec.main(t);
      if (spec.storage) {
        await open(() => page.reload({ waitUntil: 'load', timeout: 15000 }));
        await spec.persist(t);
      }
    });
    if (saved) {
      obs.restored = await t.frame.evaluate((entries) => {
        localStorage.clear();
        for (const [k, v] of entries) localStorage.setItem(k, v);
        return localStorage.length;
      }, saved).catch((e) => 'failed: ' + String(e.message || e).split('\n')[0]);
    }
  } else {
    // What the frame shows instead.
    obs.frameText = await page.evaluate(() => document.getElementById('app') ? 'frame present' : 'no frame').catch(() => '?');
    const f = page.frames()[1];
    if (f) obs.frameURL = f.url();
  }
  unwatch();
  await page.close();
  return obs;
}

// runHang: online visit and install as in runOne, then the host "sleeps":
// the server is stopped and a listener on its port accepts TCP and never
// answers, with Chromium sent there by --host-resolver-rules (the resolver
// is gone too). Times how long the wrapper page and the app take to open,
// up to HANG_CAP each.
async function runHang(run, apps, logDir) {
  const out = { label: run.label, setup: run.setup, tokens: run.tokens, params: run.params, hang: true, apps: {} };
  const server = await startApps(logDir);
  let browser = await h.launchBrowser({ spki: server.spki });
  const { spki } = server;
  const sockets = [];
  let hang;
  try {
    out.browserVersion = await h.browserVersion(browser.context);
    for (const app of apps) out.apps[app] = { app, online: await onlineVisit(browser.context, run, app) };
    await h.closeBrowser(browser, { keepProfile: true });
    await stopServer(server);
    hang = net.createServer((s) => sockets.push(s)); // accept, never answer
    await new Promise((resolve) => hang.listen(h.HTTPS_PORT, '127.0.0.1', resolve));
    browser = await h.launchBrowser({ spki, userDataDir: browser.userDataDir,
      extraArgs: ['--host-resolver-rules=MAP *.spike.test 127.0.0.1'] });
    for (const app of apps) {
      const o = out.apps[app];
      const spec = APPS[app];
      const page = await browser.context.newPage();
      const t0 = Date.now();
      try {
        o.hang = {};
        await page.goto(o.online.startURL, { waitUntil: 'commit', timeout: HANG_CAP });
        o.hang.wrapperMs = Date.now() - t0;
        const f = await appFrame(page, HANG_CAP);
        await f.waitForSelector(spec.ready, { state: 'visible', timeout: HANG_CAP });
        Object.assign(o.hang, { opens: true, ms: Date.now() - t0 });
      } catch (e) {
        Object.assign(o.hang, { opens: false, ms: Date.now() - t0, error: String(e.message || e).split('\n')[0].slice(0, 200) });
      }
      o.hang.connections = sockets.length;
      console.log(`  hang ${app}: ${JSON.stringify(o.hang)}`);
      await page.close();
    }
  } finally {
    await h.closeBrowser(browser);
    for (const s of sockets) s.destroy();
    if (hang) hang.close();
  }
  return out;
}

function verdict(o) {
  const on = o.online;
  const off = [o.emulated, o.hostGone];
  const need = ['loads', 'main'].concat(APPS[o.app].storage ? ['persists'] : []);
  const onlineOK = need.every((k) => on.steps[k] && on.steps[k].ok);
  const installs = !!(on.manifest && on.manifest.installabilityErrors && on.manifest.installabilityErrors.length === 0 &&
    on.install && on.install.launched && on.install.page && on.install.page.standalone && on.install.renders);
  const offlineOK = off.every((v) => v && ['opens', 'survives', 'reload', 'smoke'].every((k) => v.steps[k] && v.steps[k].ok) &&
    v.frameSW && !!v.frameSW.controller);
  // The host-gone step must have opened the installed app, in its window.
  const g = o.hostGone;
  const launchedOffline = !!(g && g.launchedBy === 'PWA.launch' && g.display && g.display.standalone);
  return { onlineOK, installs, offlineOK, launchedOffline, pass: onlineOK && installs && offlineOK && launchedOffline };
}

function esc(s) {
  return String(s).replace(/\|/g, '\\|').replace(/\n/g, ' ');
}

function cell(s) {
  if (!s) return '–';
  return s.ok ? 'yes' : '**no**';
}

function swCell(s) {
  if (!s) return '–';
  if (s.controller) return s.controller.replace(/\?.*$/, '').replace(/\.spike\.test:\d+/, '');
  return s.error ? '**none** (' + s.error.slice(0, 80) + ')' : '**none**';
}

function renderMarkdown(results) {
  const L = [];
  L.push(`# Q3 results, ${results.started}`, '', `Playwright ${results.playwright}`, '');
  for (const [key, r] of Object.entries(results.runs)) {
    const apps = Object.values(r.apps);
    L.push(`## ${r.label}`, '', `Chromium ${r.browserVersion}`, '');
    if (r.hang) {
      L.push('| App | Installed | Opens with the host hanging | Wrapper page committed after | App rendered after | Connections accepted |', '| --- | --- | --- | --- | --- | --- |');
      for (const o of apps) {
        const sec = (ms) => (ms === undefined ? '–' : (ms / 1000).toFixed(1) + ' s');
        L.push(`| ${o.app} | ${o.online.install && o.online.install.installed ? 'yes' : 'no'} | ${o.hang.opens ? 'yes' : '**no**'} | ${sec(o.hang.wrapperMs)} | ${o.hang.opens ? sec(o.hang.ms) : 'gave up at ' + sec(o.hang.ms)} | ${o.hang.connections} |`);
        if (o.hang.error) L.push('', `${o.app}: ${esc(o.hang.error)}`);
      }
      L.push('');
      continue;
    }
    const n = apps.filter((o) => o.verdict.pass).length;
    L.push(`**${n} of ${apps.length} pass** (online smoke check; installable and launched standalone; offline both ways: opens with the online visit's data and marker, reloads, whole smoke check, frame controlled by its service worker; host gone opened by PWA.launch in standalone).`, '');
    if (r.offlineEmulated) {
      const sr = r.offlineEmulated.serverRequests;
      L.push(`Requests that reached the server while Chromium was emulating offline: ${sr.length ? esc([...new Set(sr)].join(', ')) : 'none'}.`, '');
    }
    if (r.hostGone) L.push(`Server port answering after the server was stopped: ${r.hostGone.reachable ? '**yes**' : 'no'}.`, '');
    L.push('### Online visit', '');
    L.push('| App | Loads, main, persists | Installability errors | name / short_name | Icons | start_url keeps the setup | Wrapper SW | Frame SW | Frame SW cache (first visit) | connect-src self / wrapper | Installed, launched standalone, renders |');
    L.push('| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |');
    for (const o of apps) {
      const on = o.online;
      const m = on.manifest || {};
      const raw = m.raw || {};
      const icons = (m.icons || []).map((i) => i.actual ? `${i.sizes}=${i.actual}` : `${i.sizes} ${i.error}`).join(', ');
      const cache = on.frameSW && on.frameSW.caches ? Object.values(on.frameSW.caches).flat().map((u) => u.replace(/\?.*$/, '?…')).join(' ') : '–';
      const inst = on.install || {};
      const instText = inst.error ? '**' + inst.error.slice(0, 80) + '**' :
        `${inst.installed ? 'yes' : 'no'}, ${inst.page && inst.page.standalone ? 'standalone' : '**not standalone**'}, ${inst.renders ? 'renders' : '**does not render**'}`;
      const conn = on.connect ? `${on.connect.self} / ${on.connect.wrapper.replace(/:.*/, '')}` : '–';
      L.push(`| ${o.app} | ${cell(on.steps.loads)}, ${cell(on.steps.main)}, ${cell(on.steps.persists)} | ${m.installabilityErrors ? (m.installabilityErrors.join(', ') || 'none') : esc(m.error || '?')} | ${esc(raw.name)} / ${esc(raw.short_name)} | ${icons} | ${m.startURLSame ? 'yes' : '**no**'} | ${swCell(on.wrapperSW)} | ${swCell(on.frameSW)} | ${esc(cache)} | ${esc(conn)} | ${esc(instText)} |`);
    }
    L.push('', '### Offline', '');
    L.push('| App | Emulated: opens, survives, reload, smoke | Emulated: frame SW | Host gone: how | Host gone: opens, survives, reload, smoke | Host gone: frame SW | Standalone | Online marker found (emulated / host gone) | Verdict |');
    L.push('| --- | --- | --- | --- | --- | --- | --- | --- | --- |');
    for (const o of apps) {
      const e = o.emulated;
      const g = o.hostGone;
      const s = (v) => ['opens', 'survives', 'reload', 'smoke'].map((k) => cell(v.steps[k])).join(', ');
      const mk = (v) => (o.online.marker && v.markerFound === o.online.marker ? 'yes' : '**no**');
      L.push(`| ${o.app} | ${s(e)} | ${swCell(e.frameSW)} | ${g.launchedBy || 'start_url'} | ${s(g)} | ${swCell(g.frameSW)} | ${g.display && g.display.standalone ? 'yes' : 'no'} | ${mk(e)} / ${mk(g)} | ${o.verdict.pass ? 'pass' : '**fail**'} |`);
    }
    L.push('', '### Details', '');
    for (const o of apps) {
      const on = o.online;
      const m = on.manifest || {};
      const parts = [];
      parts.push('manifest ' + JSON.stringify(m.raw));
      if (m.errors && m.errors.length) parts.push('manifest errors: ' + JSON.stringify(m.errors));
      parts.push(`start_url ${m.startURL}; opens sandbox "${m.startURLOpens && m.startURLOpens.sandbox}"; the earlier "/?setup=" start_url would open sandbox "${m.oldStartURLSandbox}"`);
      parts.push(`head: apple-touch-icon ${m.head && m.head.appleTouchIcon}, theme-color ${m.head && m.head.themeColor}`);
      parts.push('wrapper caches: ' + JSON.stringify(on.wrapperSW.caches));
      parts.push('frame SW at first: ' + JSON.stringify(on.frameSW));
      if (on.connect && on.connect.violations.length) parts.push('connect violations: ' + on.connect.violations.join(', '));
      if (on.csp && on.csp.length) parts.push('CSP reports online: ' + [...new Set(on.csp.map((c) => `${c.host} ${c.directive} ${c.blocked}`))].join('; '));
      if (on.install && on.install.page) parts.push('launched page: ' + JSON.stringify(on.install.page));
      const swr = [...new Set(on.swRequests)];
      if (swr.length) parts.push('service worker requests online: ' + swr.slice(0, 8).join(', '));
      for (const [k, v] of [['online', on], ['emulated', o.emulated], ['host gone', o.hostGone]]) {
        const failed = Object.entries(v.steps).filter(([, s]) => !s.ok).map(([n, s]) => `${n}: ${s.error}`);
        if (failed.length) parts.push(`${k} failures: ` + failed.join('; '));
        if (v.notes.length) parts.push(`${k} notes: ` + v.notes.join('; '));
        if (v.errors.length) parts.push(`${k} page errors: ` + [...new Set(v.errors)].slice(0, 3).join(' | '));
        const cons = [...new Set(v.console)].filter((c) => !/favicon/.test(c));
        if (cons.length) parts.push(`${k} console: ` + cons.slice(0, 4).join(' | '));
        if (v.frameURL) parts.push(`${k} frame URL: ${v.frameURL}`);
        if (k !== 'online') parts.push(`${k} marker: ${v.markerFound === on.marker ? 'the online visit\'s' : 'NOT the online visit\'s (' + v.markerFound + ')'}${v.restored !== undefined ? ', storage put back (' + v.restored + ' keys)' : ''}`);
      }
      if (o.hostGone.display) parts.push('host gone display: ' + JSON.stringify(o.hostGone.display));
      L.push(`- **${o.app}**: ` + esc(parts.join('. ')));
    }
    L.push('');
  }
  return L.join('\n') + '\n';
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
