#!/bin/bash
# Grok Build / Cursor Cloud baseInstall: install the pinned mise binary.
# Runs as a login shell and may start in /agent or a repository folder, so
# this script begins in /tmp. Checksums are from
# https://github.com/jdx/mise/releases/download/v2026.12.2/SHASUMS256.txt
# (same pins as .sandbox/humhive/humhive.dockerfile).
set -euo pipefail

cd /tmp

MISE_VERSION=2026.12.2
MISE_SHA256_X64=62bd46c1de00bdb9f6907cad40317f0c0f27dd2df0e1633974a9fc6a156fc79d
MISE_SHA256_ARM64=24c87c6acaa19b90ed94acaa7ff4771aec94e0b6d785bb066019b1094a214005

log() { echo "humhive-mise: $*"; }

if command -v mise >/dev/null 2>&1; then
  current="$(mise --version 2>/dev/null | awk '{print $1}')"
  if [ "$current" = "$MISE_VERSION" ] && [ -x /usr/local/bin/mise ]; then
    log "mise $MISE_VERSION already installed"
    exit 0
  fi
fi

case "$(uname -m)" in
  x86_64) arch=x64; sha="$MISE_SHA256_X64" ;;
  aarch64|arm64) arch=arm64; sha="$MISE_SHA256_ARM64" ;;
  *) echo "humhive-mise: unsupported architecture $(uname -m)" >&2; exit 1 ;;
esac

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT

tarball="mise-v${MISE_VERSION}-linux-${arch}.tar.gz"
url="https://github.com/jdx/mise/releases/download/v${MISE_VERSION}/${tarball}"

log "downloading $tarball"
curl -fsSL --retry 5 --retry-delay 2 -o "$tmpdir/$tarball" "$url"
echo "${sha}  $tmpdir/$tarball" | sha256sum -c -

tar -xzf "$tmpdir/$tarball" -C "$tmpdir" mise/bin/mise
sudo install -m 0755 "$tmpdir/mise/bin/mise" /usr/local/bin/mise

hash -r 2>/dev/null || true
/usr/local/bin/mise --version
log "installed mise $MISE_VERSION to /usr/local/bin/mise"
