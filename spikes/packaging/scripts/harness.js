// Shared harness for the packaging spike's browser scripts: starts the Go
// server, points Chromium at our resolver, launches Chromium, and reads the
// logs back. Throwaway code (see docs/spikes/packaging.md, "Spike code").
'use strict';

const { spawn, spawnSync } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { chromium } = require('playwright');

const MODULE_DIR = path.resolve(__dirname, '..');
const REPO_DIR = path.resolve(MODULE_DIR, '..', '..');
const HTTPS_PORT = 8443;
const ATTACKER = 'attacker.test';

// Chromium on Linux reads /etc/resolv.conf for its own DNS client. To send
// every lookup to our resolver (which logs it), the script re-runs itself
// in a private mount namespace where /etc/resolv.conf says
// "nameserver 127.0.0.1". Nothing outside that process tree changes. Needs
// root (or CAP_SYS_ADMIN) and util-linux's unshare.
//
// Returns true if this process is the outer one and has already run the
// script inside the namespace; the caller should exit then.
function reexecInNamespace(outDir) {
  if (process.env.SPIKE_NS === '1') return false;
  fs.mkdirSync(outDir, { recursive: true });
  const resolv = path.join(outDir, 'resolv.conf');
  fs.writeFileSync(resolv, 'nameserver 127.0.0.1\noptions attempts:1 timeout:1\n');
  const inner = ['mount', '--bind', resolv, '/etc/resolv.conf'].map(shellQuote).join(' ') +
    ' && exec ' + [process.execPath, ...process.argv.slice(1)].map(shellQuote).join(' ');
  const r = spawnSync('unshare', ['--mount', 'sh', '-c', inner], {
    stdio: 'inherit',
    env: Object.assign({}, process.env, { SPIKE_NS: '1', SPIKE_OUT: outDir }),
  });
  if (r.error) throw r.error;
  process.exitCode = r.status === null ? 1 : r.status;
  return true;
}

function shellQuote(s) {
  return "'" + String(s).replace(/'/g, "'\\''") + "'";
}

// startServer builds and starts the Go server with logs in logDir, and
// waits until it is listening.
async function startServer(logDir, extraArgs = []) {
  const build = spawnSync('go', ['build', '-o', 'bin/spikeserver', '.'], { cwd: MODULE_DIR, stdio: 'inherit' });
  if (build.status !== 0) throw new Error('go build failed');
  fs.mkdirSync(logDir, { recursive: true });
  // Loopback only: nothing on the network can reach the test server.
  const args = ['-logdir', logDir, '-dns-addr', '127.0.0.1:53', '-https-addr', '127.0.0.1:' + HTTPS_PORT,
    '-http-addr', '127.0.0.1:8080', '-udp-addrs', '127.0.0.1:3478,127.0.0.1:3479,127.0.0.1:' + HTTPS_PORT, ...extraArgs];
  const proc = spawn(path.join(MODULE_DIR, 'bin', 'spikeserver'), args, { cwd: MODULE_DIR });
  const serverLog = fs.createWriteStream(path.join(logDir, 'server.log'));
  proc.stdout.pipe(serverLog);
  await new Promise((resolve, reject) => {
    let seen = '';
    const timer = setTimeout(() => reject(new Error('server did not start:\n' + seen)), 30000);
    proc.stderr.on('data', (d) => {
      serverLog.write(d);
      seen += d;
      if (seen.includes('HTTPS for')) { clearTimeout(timer); resolve(); }
    });
    proc.on('exit', (code) => { clearTimeout(timer); reject(new Error('server exited ' + code + ':\n' + seen)); });
  });
  const spki = fs.readFileSync(path.join(MODULE_DIR, '.state', 'spki.txt'), 'utf8').trim();
  return { proc, spki, stop: () => proc.kill() };
}

// Playwright's own switches that change what the network or storage does.
// They are dropped so Chromium behaves more like a user's browser:
// --disable-features turns off third-party storage partitioning (which
// matters for Q2), HTTPS upgrades and optimisation hints; the other turns
// off background networking. --disable-field-trial-config is kept: without
// it Chromium applies its field-trial testing config, which stable Chrome
// does not use. The feature list is
// Playwright 1.63's, so its exact switch can be named here;
// checkCommandLine fails the run if a different version still passes it.
const PLAYWRIGHT_DISABLED_FEATURES = ['AvoidUnnecessaryBeforeUnloadCheckSync', 'DestroyProfileOnBrowserClose',
  'DialMediaRouteProvider', 'GlobalMediaControls', 'HttpsUpgrades', 'LensOverlay', 'MediaRouter', 'PaintHolding',
  'ThirdPartyStoragePartitioning', 'BlockOriginHeaderModificationOnRedirect', 'Translate', 'AutoDeElevate',
  'OptimizationHints', 'msForceBrowserSignIn', 'msEdgeUpdateLaunchServicesPreferredVersion'];
const DROPPED_DEFAULT_ARGS = [
  '--disable-popup-blocking', // keep Chrome's normal pop-up blocker on
  '--disable-background-networking',
  '--disable-features=' + PLAYWRIGHT_DISABLED_FEATURES.join(','),
];

// launchBrowser starts Chromium with a fresh, non-incognito profile.
// Playwright's default browser contexts are incognito-like, and there
// Chromium skips dns-prefetch and preconnect, so a persistent context is
// used. The leaf certificates are trusted by their SPKI hashes, which
// (unlike ignoreHTTPSErrors) also lets service workers register. Close it
// with closeBrowser, which also deletes the profile unless asked to keep
// it; pass a kept profile back as userDataDir to start Chromium again on it
// (question 3 does, to open apps in a fresh browser after an online visit).
// extraArgs are added to Chromium's command line; contextOptions to
// Playwright's context options (the backup run sets timezoneId).
async function launchBrowser({ spki, netLog, userDataDir, extraArgs = [], contextOptions = {} }) {
  userDataDir = userDataDir || fs.mkdtempSync(path.join(os.tmpdir(), 'spike-profile-'));
  const args = ['--no-proxy-server', '--ignore-certificate-errors-spki-list=' + spki, ...extraArgs];
  if (netLog) args.push('--log-net-log=' + netLog, '--net-log-capture-mode=Default');
  const context = await chromium.launchPersistentContext(userDataDir, {
    channel: 'chromium', // full Chromium in new headless mode, not the headless shell
    acceptDownloads: true,
    args,
    ignoreDefaultArgs: DROPPED_DEFAULT_ARGS,
    viewport: { width: 800, height: 900 },
    ...contextOptions,
  });
  const browser = { context, userDataDir };
  browser.commandLine = await checkCommandLine(context);
  return browser;
}

async function closeBrowser({ context, userDataDir }, { keepProfile = false } = {}) {
  await context.close();
  if (!keepProfile) fs.rmSync(userDataDir, { recursive: true, force: true });
}

// checkCommandLine returns Chromium's command line and fails if Playwright
// still disables a feature that matters here.
async function checkCommandLine(context) {
  const page = await context.newPage();
  await page.goto('chrome://version');
  const commandLine = (await page.textContent('#command_line')).split(/\s+(?=--)/);
  await page.close();
  const disabled = commandLine.filter((a) => a.startsWith('--disable-features=')).join(',');
  for (const f of ['ThirdPartyStoragePartitioning', 'HttpsUpgrades', 'OptimizationHints']) {
    if (disabled.includes(f)) throw new Error('Chromium still runs with ' + f + ' disabled; update PLAYWRIGHT_DISABLED_FEATURES');
  }
  return commandLine;
}

// browserVersion reads the version from a persistent context, which has
// no Browser object to ask.
async function browserVersion(context) {
  const page = await context.newPage();
  const cdp = await context.newCDPSession(page);
  const v = await cdp.send('Browser.getVersion');
  await page.close();
  return v.product;
}

function wrapperURL(app, setup, tokens, params) {
  const q = new URLSearchParams(Object.assign({ setup }, tokens && tokens.length ? { tokens: tokens.join(',') } : {}, params));
  return `https://${app}.spike.test:${HTTPS_PORT}/?${q}`;
}

// frameURL is the app document on its frame host, used for the control
// (setup=none: top level, no sandbox, no CSP).
function frameURL(app, setup, params) {
  const q = new URLSearchParams(Object.assign({ setup }, params));
  return `https://${app}-app.spike.test:${HTTPS_PORT}/?${q}`;
}

function readJsonl(logDir, kind) {
  const file = path.join(logDir, kind + '.jsonl');
  if (!fs.existsSync(file)) return [];
  return fs.readFileSync(file, 'utf8').split('\n').filter(Boolean).map((line) => {
    const e = JSON.parse(line);
    e.t = Date.parse(e.time);
    e.raw = line;
    return e;
  });
}

// readNetLog returns the net log's events as { type, text } where text is
// the event's parameters as JSON. In Default capture mode the log has URLs,
// host names and headers, but no bodies.
function readNetLog(file) {
  let text = fs.readFileSync(file, 'utf8').trim();
  // Chromium may leave the file unterminated if it was killed.
  if (!text.endsWith('}')) text = text.replace(/,\s*$/, '') + ']}';
  const log = JSON.parse(text);
  const names = {};
  for (const [name, num] of Object.entries(log.constants.logEventTypes)) names[num] = name;
  return log.events.filter((e) => e.params).map((e) => ({ type: names[e.type], text: JSON.stringify(e.params) }));
}

// controlCheck makes requests from outside the sandbox (an attacker page
// with no CSP) and reports which logs saw them. A log that misses its
// control proves nothing when it is silent later.
async function controlCheck(context, key, logDir) {
  const tok = 'ctl-' + key;
  const page = await context.newPage();
  const t0 = Date.now();
  await page.goto(`https://${tok}.attacker.test:${HTTPS_PORT}/control?tok=${tok}`);
  await page.waitForFunction(() => document.title === 'done', null, { timeout: 10000 }).catch(() => {});
  await page.waitForTimeout(500);
  await page.close();
  const t1 = Date.now();
  const has = (kind, pred) => readJsonl(logDir, kind).some(pred);
  return {
    tok, t0, t1,
    http: has('attacker', (e) => e.host.startsWith(tok + '.attacker')),
    httpFetch: has('attacker', (e) => e.host.startsWith(tok + '-fetch.')),
    dns: has('dns', (e) => e.name === tok + '-dns.attacker.test'),
    tlsPreconnect: has('tls', (e) => e.sni === tok + '-pc.attacker.test'),
    udp: has('udp', (e) => e.t >= t0 && e.t <= t1),
  };
}

module.exports = {
  MODULE_DIR, REPO_DIR, HTTPS_PORT, ATTACKER,
  reexecInNamespace, startServer, launchBrowser, closeBrowser, browserVersion, wrapperURL, frameURL, readJsonl, readNetLog, controlCheck,
};
