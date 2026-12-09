#!/usr/bin/env node
// The packager's fetch step (question 2): fetches every approved library in
// allowlist.json into .vendor/ (git-ignored) and writes .vendor/manifest.json,
// which the Go server reads to rewrite each URL to the local copy with SRI.
//
// Every library comes from its npm package tarball, checked against the
// registry's sha512 integrity, never from the CDN URL in the app: the
// allowlist maps a URL to package@version and a file, not to the CDN's exact
// bytes (jsDelivr's .min.js files are its own re-minification). The file
// must then match its sha384 pin in allowlist.json; a library without a pin
// is an error. Uses curl, so the environment's proxy settings apply. Must
// run outside the harness's mount namespace (q2.js calls it before
// re-running itself there).
//
// Usage: node scripts/vendor.js [--force]
'use strict';

const crypto = require('crypto');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { spawnSync } = require('child_process');

const MODULE_DIR = path.resolve(__dirname, '..');
const VENDOR_DIR = path.join(MODULE_DIR, '.vendor');
const MANIFEST = path.join(VENDOR_DIR, 'manifest.json');

function curl(url, out) {
  const r = spawnSync('curl', ['-fsSL', '--max-time', '120', '-o', out, url], { encoding: 'utf8' });
  return r.status === 0 ? '' : (r.stderr || 'curl exit ' + r.status).trim();
}

function sha(alg, buf, enc = 'base64') {
  return crypto.createHash(alg).update(buf).digest(enc);
}

// fromNpm downloads the package tarball, checks its integrity against the
// registry, and extracts only the one file into a new, empty directory.
function fromNpm(lib) {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'vendor-'));
  try {
    const metaFile = path.join(tmp, 'meta.json');
    let err = curl(`https://registry.npmjs.org/${lib.package}/${lib.version}`, metaFile);
    if (err) throw new Error('npm metadata: ' + err);
    const meta = JSON.parse(fs.readFileSync(metaFile, 'utf8'));
    const tgz = path.join(tmp, 'package.tgz');
    err = curl(meta.dist.tarball, tgz);
    if (err) throw new Error('npm tarball: ' + err);
    const [alg, want] = meta.dist.integrity.split('-');
    const got = sha(alg, fs.readFileSync(tgz));
    if (got !== want) throw new Error(`tarball ${alg} is ${got}, registry says ${want}`);
    const member = 'package/' + (lib.npmFile || lib.file);
    const outDir = path.join(tmp, 'x');
    fs.mkdirSync(outDir);
    const r = spawnSync('tar', ['-xzf', tgz, '-C', outDir, '--no-same-owner', member], { encoding: 'utf8' });
    if (r.status !== 0) throw new Error('tar: ' + r.stderr);
    return {
      body: fs.readFileSync(path.join(outDir, member)),
      from: `npm ${lib.package}@${lib.version} ${member} (tarball ${meta.dist.integrity})`,
      source: 'npm:' + (lib.npmFile || lib.file),
      file: lib.npmFile || lib.file,
    };
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
}

function pinFor(lib) {
  return lib.pins && lib.pins['npm:' + (lib.npmFile || lib.file)];
}

function ensureVendored({ force = false, log = console.log } = {}) {
  const allow = JSON.parse(fs.readFileSync(path.join(MODULE_DIR, 'allowlist.json'), 'utf8'));
  // Reuse the cache only if it holds exactly the libraries allowlist.json
  // lists now, each pinned and with its current pin (the Go server
  // re-checks the bytes). A library removed from the allowlist means a
  // refetch, so it is no longer served.
  if (!force && fs.existsSync(MANIFEST)) {
    const m = JSON.parse(fs.readFileSync(MANIFEST, 'utf8'));
    const current = (lib) => m.libraries.some((l) => l.url === lib.url && l.pinned && l.sha384 === pinFor(lib));
    const sameSet = m.libraries.length === allow.libraries.length &&
      m.libraries.every((l) => allow.libraries.some((lib) => lib.url === l.url));
    if (sameSet && allow.libraries.every(current)) return m;
  }
  const out = { fetched: new Date().toISOString(), libraries: [] };
  for (const lib of allow.libraries) {
    const pin = pinFor(lib);
    if (!pin) throw new Error(`${lib.url}: no pin for npm:${lib.npmFile || lib.file} in allowlist.json`);
    const got = fromNpm(lib);
    const sha384 = 'sha384-' + sha('sha384', got.body);
    if (pin !== sha384) throw new Error(`${lib.url}: ${got.source} is ${sha384}, pinned ${pin}`);
    const rel = path.join(`${lib.package}@${lib.version}`, got.file);
    fs.mkdirSync(path.dirname(path.join(VENDOR_DIR, rel)), { recursive: true });
    fs.writeFileSync(path.join(VENDOR_DIR, rel), got.body);
    out.libraries.push({ url: lib.url, path: rel.split(path.sep).join('/'), sha384, from: got.from, pinned: true });
    log(`vendor: ${lib.url} -> .vendor/${rel} (${got.body.length} bytes, ${sha384}, matches pin)`);
  }
  fs.writeFileSync(MANIFEST, JSON.stringify(out, null, 2) + '\n');
  return out;
}

module.exports = { ensureVendored };

if (require.main === module) {
  try {
    ensureVendored({ force: process.argv.includes('--force') });
  } catch (e) {
    console.error(e.message);
    process.exit(1);
  }
}
