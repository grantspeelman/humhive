#!/usr/bin/env node
// The packager's fetch step (question 2): fetches every approved library in
// allowlist.json into .vendor/ (git-ignored) and writes .vendor/manifest.json,
// which the Go server reads to rewrite each URL to the local copy with SRI.
//
// For each library it tries the exact URL first; if that fails (here,
// jsDelivr is blocked by the egress proxy), it takes the file from the npm
// package tarball instead, checked against the registry's sha512 integrity.
// The bytes are then checked against the pin in allowlist.json for that
// source, if there is one. Uses curl, so the environment's proxy settings
// apply. Must run outside the harness's mount namespace (q2.js calls it
// before re-running itself there).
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

function fromURL(lib) {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'vendor-'));
  try {
    const out = path.join(tmp, 'file');
    const err = curl(lib.url, out);
    if (err) throw new Error(err);
    return { body: fs.readFileSync(out), from: lib.url, source: lib.url, file: lib.file };
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
}

function ensureVendored({ force = false, log = console.log } = {}) {
  const allow = JSON.parse(fs.readFileSync(path.join(MODULE_DIR, 'allowlist.json'), 'utf8'));
  if (!force && fs.existsSync(MANIFEST)) {
    const m = JSON.parse(fs.readFileSync(MANIFEST, 'utf8'));
    const have = new Set(m.libraries.map((l) => l.url));
    if (allow.libraries.every((l) => have.has(l.url))) return m;
  }
  const out = { fetched: new Date().toISOString(), libraries: [] };
  for (const lib of allow.libraries) {
    let got;
    try {
      got = fromURL(lib);
    } catch (e) {
      log(`vendor: ${lib.url} failed (${e.message.split('\n')[0]}); trying the npm tarball`);
      got = fromNpm(lib);
    }
    const sha384 = 'sha384-' + sha('sha384', got.body);
    const pin = lib.pins && lib.pins[got.source];
    if (pin && pin !== sha384) throw new Error(`${lib.url}: ${got.source} is ${sha384}, pinned ${pin}`);
    const rel = path.join(`${lib.package}@${lib.version}`, got.file);
    fs.mkdirSync(path.dirname(path.join(VENDOR_DIR, rel)), { recursive: true });
    fs.writeFileSync(path.join(VENDOR_DIR, rel), got.body);
    out.libraries.push({ url: lib.url, path: rel.split(path.sep).join('/'), sha384, from: got.from, pinned: !!pin });
    log(`vendor: ${lib.url} -> .vendor/${rel} (${got.body.length} bytes, ${sha384}${pin ? ', matches pin' : ', NOT PINNED'})`);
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
