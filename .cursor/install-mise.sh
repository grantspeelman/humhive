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
# Unpacked binaries from the same SHASUMS256.txt (linux-x64 / linux-arm64).
MISE_BIN_SHA256_X64=dac16fb5eb713f043378f016d1c0b62119e19023e6a469e56504f0f10cb1bab5
MISE_BIN_SHA256_ARM64=66c361edebb8c9d348db2772b6d585fbe1d8aaf28bf35786773a5fbe012420f7

log() { echo "humhive-mise: $*"; }
fail() { echo "humhive-mise: $*" >&2; exit 1; }

case "$(uname -m)" in
  x86_64) arch=x64; sha="$MISE_SHA256_X64"; bin_sha="$MISE_BIN_SHA256_X64" ;;
  aarch64|arm64) arch=arm64; sha="$MISE_SHA256_ARM64"; bin_sha="$MISE_BIN_SHA256_ARM64" ;;
  *) fail "unsupported architecture $(uname -m); use linux x86_64 or arm64, then run bash .cursor/install-mise.sh" ;;
esac

if command -v mise >/dev/null 2>&1; then
  current="$(mise --version 2>/dev/null | awk '{print $1}')"
  if [ "$current" = "$MISE_VERSION" ] && [ -x /usr/local/bin/mise ]; then
    if echo "${bin_sha}  /usr/local/bin/mise" | sha256sum -c - >/dev/null; then
      installed="$(/usr/local/bin/mise --version 2>/dev/null | awk '{print $1}')"
      if [ "$installed" = "$MISE_VERSION" ]; then
        log "mise $MISE_VERSION already installed"
        exit 0
      fi
      log "/usr/local/bin/mise --version is ${installed:-unknown}, want $MISE_VERSION; reinstalling"
    else
      log "mise $MISE_VERSION is on PATH but /usr/local/bin/mise failed the SHA-256 check; reinstalling"
    fi
  fi
fi

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT

tarball="mise-v${MISE_VERSION}-linux-${arch}.tar.gz"
url="https://github.com/jdx/mise/releases/download/v${MISE_VERSION}/${tarball}"

log "downloading $tarball"
curl -fsSL --proto '=https' --proto-redir '=https' --retry 5 --retry-delay 2 -o "$tmpdir/$tarball" "$url" \
  || fail "download of $tarball failed; check the network, then run bash .cursor/install-mise.sh"
echo "${sha}  $tmpdir/$tarball" | sha256sum -c - \
  || fail "SHA-256 mismatch for $tarball; run bash .cursor/install-mise.sh again"

tar -xzf "$tmpdir/$tarball" -C "$tmpdir" mise/bin/mise
sudo install -m 0755 "$tmpdir/mise/bin/mise" /usr/local/bin/mise
echo "${bin_sha}  /usr/local/bin/mise" | sha256sum -c - \
  || fail "installed /usr/local/bin/mise failed the SHA-256 check; run bash .cursor/install-mise.sh again"

hash -r 2>/dev/null || true
/usr/local/bin/mise --version
log "installed mise $MISE_VERSION to /usr/local/bin/mise"
