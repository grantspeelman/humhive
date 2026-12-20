#!/bin/bash
# Grok Build / Cursor Cloud install: toolchain, git hooks and test
# dependencies. Idempotent. Runs as a login shell; do not rely on ~/.bashrc
# or `mise activate`. Tools go on PATH through /usr/local/bin.
set -euo pipefail

log() { echo "humhive-install: $*"; }
fail() { echo "humhive-install: $*" >&2; exit 1; }

looks_like_humhive() {
  local d=$1
  [ -f "$d/mise.toml" ] && [ -f "$d/.cursor/install.sh" ] && [ -f "$d/AGENTS.md" ]
}

find_repo() {
  local d root
  if root="$(git rev-parse --show-toplevel 2>/dev/null)" && looks_like_humhive "$root"; then
    printf '%s\n' "$root"
    return 0
  fi
  d="$PWD"
  while [ "$d" != / ]; do
    if looks_like_humhive "$d"; then
      printf '%s\n' "$d"
      return 0
    fi
    d="$(dirname "$d")"
  done
  if looks_like_humhive /workspace; then
    printf '%s\n' /workspace
    return 0
  fi
  if [ -d /agent/repos ]; then
    for d in /agent/repos/*; do
      if looks_like_humhive "$d"; then
        printf '%s\n' "$d"
        return 0
      fi
    done
  fi
  return 1
}

linux_arm64() {
  case "$(uname -sm)" in
    "Linux aarch64"|"Linux arm64") return 0 ;;
    *) return 1 ;;
  esac
}

repo="$(find_repo)" || fail "cannot find the Humhive checkout (tried git, \$PWD, /workspace and /agent/repos). Clone Humhive, cd to its root, and run bash .cursor/install.sh"
cd "$repo"
log "repository $repo"

playwright_arch() {
  case "$(uname -m)" in
    x86_64) printf '%s\n' amd64 ;;
    aarch64|arm64) printf '%s\n' arm64 ;;
    *) fail "unsupported architecture $(uname -m) for Playwright browsers; use linux x86_64 or arm64, then run bash .cursor/install.sh" ;;
  esac
}

check_playwright_inputs() {
  local arch installer hashes
  arch="$(playwright_arch)"
  installer="$repo/.sandbox/humhive/playwright/install-browsers.sh"
  hashes="$repo/.cursor/playwright/webkit-${arch}.sha256"
  [ -f "$installer" ] || fail "missing $installer; restore the sandbox Playwright installer and run bash .cursor/install.sh"
  [ -f "$repo/.sandbox/humhive/playwright/browsers-${arch}.sha256" ] \
    || fail "missing Chromium hash file for $arch; restore .sandbox/humhive/playwright/browsers-${arch}.sha256 and run bash .cursor/install.sh"
  [ -f "$hashes" ] || fail "missing $hashes; restore the WebKit hash file and run bash .cursor/install.sh"
}

# Fail before mise or package installs if the hash-checked browser files are gone.
check_playwright_inputs

export PATH="/usr/local/bin:$PATH"

# Always run the pinned installer so /usr/local/bin/mise is hash-checked,
# even when a matching version is already on PATH.
log "ensuring mise 2026.12.2 with .cursor/install-mise.sh"
bash "$repo/.cursor/install-mise.sh" \
  || fail "install-mise.sh failed; run bash .cursor/install-mise.sh, then bash .cursor/install.sh"
hash -r 2>/dev/null || true
command -v mise >/dev/null 2>&1 || fail "mise is not on PATH after install-mise.sh; run bash .cursor/install-mise.sh, then bash .cursor/install.sh"
[ "$(mise --version | awk '{print $1}')" = "2026.12.2" ] || fail "mise is $(mise --version), want 2026.12.2; run bash .cursor/install-mise.sh, then bash .cursor/install.sh"

mise trust --quiet mise.toml || fail "mise trust failed; run mise trust, then bash .cursor/install.sh"
mise install --locked --yes || fail "mise install --locked failed; run mise install --locked, then bash .cursor/install.sh"
mise reshim

shims="${MISE_DATA_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/mise}/shims"
[ -d "$shims" ] || fail "mise shims directory missing: $shims; run bash .cursor/install.sh again"

tools=(agent-apropos dart flutter go gofmt lefthook node npm npx playwright ruby rake jscpd)
for tool in "${tools[@]}"; do
  if linux_arm64 && { [ "$tool" = dart ] || [ "$tool" = flutter ]; }; then
    log "skipping $tool on Linux arm64"
    continue
  fi
  src=""
  if [ -x "$shims/$tool" ]; then
    src="$shims/$tool"
  elif src="$(mise which "$tool" 2>/dev/null)"; then
    :
  else
    fail "$tool is not available from mise after install; run bash .cursor/install.sh again"
  fi
  sudo ln -sfn "$src" "/usr/local/bin/$tool"
done

# The image PATH puts /usr/local/cargo/bin and nvm ahead of /usr/local/bin,
# and the agent Node lives in /exec-daemon. Link Node's commands into
# cargo/bin so `node`/`npm`/`npx` resolve to the mise pins without changing
# the image Node binary.
if [ -d /usr/local/cargo/bin ]; then
  for tool in node npm npx; do
    sudo ln -sfn "/usr/local/bin/$tool" "/usr/local/cargo/bin/$tool"
  done
fi

# Login shells source /etc/profile.d. Prepend /usr/local/bin so later
# login commands see the pins. Install itself does not rely on this.
if [ -d /etc/profile.d ]; then
  sudo tee /etc/profile.d/humhive-toolchain.sh >/dev/null <<'EOF'
# Humhive Grok Build toolchain. Prepend /usr/local/bin so login shells find
# mise's pins before nvm's Node.
export PATH="/usr/local/bin:$PATH"
EOF
  sudo chmod 0644 /etc/profile.d/humhive-toolchain.sh
fi

install_lefthook() {
  # Cursor Cloud sets core.hooksPath to a dispatcher. lefthook refuses any
  # custom hooksPath, so unset it for the install and put the dispatcher
  # back afterwards. The dispatcher still runs the original hooks.
  local current
  current="$(git config --get core.hooksPath || true)"
  if [ -z "$current" ]; then
    lefthook install
    return
  fi
  log "core.hooksPath is $current; unsetting it while lefthook installs"
  git config --unset-all --local core.hooksPath
  if lefthook install; then
    git config --local core.hooksPath "$current"
    return 0
  fi
  git config --local core.hooksPath "$current"
  return 1
}
install_lefthook || fail "lefthook install failed; run bash .cursor/install.sh"

mise exec -- go mod download || fail "go mod download failed; run mise exec -- go mod download, then bash .cursor/install.sh"

if linux_arm64; then
  log "skipping Flutter steps on Linux arm64"
else
  mise exec -- flutter config --no-analytics >/dev/null
  mise exec -- dart --disable-analytics >/dev/null
  (cd frontend && mise exec -- flutter pub get --enforce-lockfile) \
    || fail "flutter pub get failed; run cd frontend && mise exec -- flutter pub get --enforce-lockfile, then bash .cursor/install.sh"
fi

if [ -f e2e/package-lock.json ]; then
  (cd e2e && mise exec -- npm ci --ignore-scripts --no-audit --no-fund) \
    || fail "npm ci in e2e failed; run cd e2e && mise exec -- npm ci, then bash .cursor/install.sh"
fi

if [ -f tools/remark/package-lock.json ]; then
  (cd tools/remark && mise exec -- npm ci --ignore-scripts --no-audit --no-fund) \
    || fail "npm ci in tools/remark failed; run cd tools/remark && mise exec -- npm ci, then bash .cursor/install.sh"
fi

# Browsers for rake e2e. Chromium and WebKit zips are fetched from
# cdn.playwright.dev, checked against committed SHA-256 files, then unpacked
# from a local server. Chromium and ffmpeg reuse the sandbox hash files;
# WebKit hashes live in .cursor/playwright/. A missing browser is fatal.
install_playwright_browsers() {
  local arch cache dest hashes installer
  check_playwright_inputs
  arch="$(playwright_arch)"
  installer="$repo/.sandbox/humhive/playwright/install-browsers.sh"
  hashes="$repo/.cursor/playwright/webkit-${arch}.sha256"

  log "installing Playwright system libraries for Chromium and WebKit"
  mise exec -- playwright install-deps chromium webkit \
    || fail "playwright install-deps chromium webkit failed; install the missing system libraries, then run bash .cursor/install.sh"

  cache="$(mktemp -d)"
  dest="${PLAYWRIGHT_BROWSERS_PATH:-$HOME/.cache/ms-playwright}"
  mkdir -p "$dest"

  log "fetching hash-checked Chromium, ffmpeg and WebKit zips"
  if ! mise exec -- bash "$installer" fetch "$arch" "$cache" "$hashes"; then
    rm -rf "$cache"
    fail "hash-checked browser download failed; check the network and the hash files, then run bash .cursor/install.sh"
  fi

  log "installing Chromium and WebKit from the hash-checked zips"
  if ! mise exec -- bash "$installer" install "$arch" "$cache" "$dest" "$hashes" chromium webkit; then
    rm -rf "$cache"
    fail "hash-checked Chromium and WebKit install failed; run bash .cursor/install.sh again"
  fi
  rm -rf "$cache"

  compgen -G "$dest/chromium-*" >/dev/null \
    || fail "Chromium is not installed in $dest after the hash-checked install; run bash .cursor/install.sh again"
  compgen -G "$dest/webkit-*" >/dev/null \
    || fail "WebKit is not installed in $dest after the hash-checked install; run bash .cursor/install.sh again"
}
install_playwright_browsers

log "toolchain ready"
mise exec -- ruby --version
mise exec -- node --version
mise exec -- go version
