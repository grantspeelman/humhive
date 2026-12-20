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

repo="$(find_repo)" || fail "cannot find the Humhive checkout (tried git, \$PWD, /workspace and /agent/repos)"
cd "$repo"
log "repository $repo"

export PATH="/usr/local/bin:$PATH"

if ! command -v mise >/dev/null 2>&1 || [ "$(mise --version 2>/dev/null | awk '{print $1}')" != "2026.12.2" ]; then
  log "mise missing or not 2026.12.2; running .cursor/install-mise.sh"
  bash "$repo/.cursor/install-mise.sh"
  hash -r 2>/dev/null || true
fi
command -v mise >/dev/null 2>&1 || fail "mise is not on PATH after install-mise.sh"
[ "$(mise --version | awk '{print $1}')" = "2026.12.2" ] || fail "mise is $(mise --version), want 2026.12.2"

mise trust --quiet mise.toml
mise install --locked --yes
mise reshim

shims="${MISE_DATA_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/mise}/shims"
[ -d "$shims" ] || fail "mise shims directory missing: $shims"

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
    fail "$tool is not available from mise after install"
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

# Login shells source ~/.bashrc, which lets nvm prepend Node 22 after
# /etc/profile.d. Prepend /usr/local/bin at the end of bashrc so later
# login commands see the pins. Install itself does not rely on this.
if [ -d /etc/profile.d ]; then
  sudo tee /etc/profile.d/humhive-toolchain.sh >/dev/null <<'EOF'
# Humhive Grok Build toolchain. Prepend /usr/local/bin so login shells find
# mise's pins before nvm's Node.
export PATH="/usr/local/bin:$PATH"
EOF
  sudo chmod 0644 /etc/profile.d/humhive-toolchain.sh
fi
bashrc="${HOME}/.bashrc"
marker="# humhive-grok-toolchain-path"
if [ -f "$bashrc" ] && ! grep -qxF "$marker" "$bashrc"; then
  printf '\n%s\n%s\n' "$marker" 'export PATH="/usr/local/bin:$PATH"' >> "$bashrc"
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
install_lefthook

mise exec -- go mod download

if linux_arm64; then
  log "skipping Flutter steps on Linux arm64"
else
  mise exec -- flutter config --no-analytics >/dev/null
  mise exec -- dart --disable-analytics >/dev/null
  (cd frontend && mise exec -- flutter pub get --enforce-lockfile)
fi

if [ -f e2e/package-lock.json ]; then
  (cd e2e && mise exec -- npm ci --ignore-scripts --no-audit --no-fund)
fi

if [ -f tools/remark/package-lock.json ]; then
  (cd tools/remark && mise exec -- npm ci --ignore-scripts --no-audit --no-fund)
fi

# Browsers for rake e2e. Chromium is required; WebKit is attempted and
# reported if this image cannot install it.
install_playwright_browsers() {
  local pw=(mise exec -- playwright install --with-deps chromium webkit)
  if "${pw[@]}"; then
    return 0
  fi
  log "Playwright Chromium+WebKit with deps failed; retrying Chromium with deps"
  mise exec -- playwright install --with-deps chromium
  log "trying WebKit without treating a failure as fatal"
  if ! mise exec -- playwright install webkit; then
    log "WebKit install failed; Chromium is installed. rake \"e2e[chromium]\" still works."
  fi
}
install_playwright_browsers

log "toolchain ready"
mise exec -- ruby --version
mise exec -- node --version
mise exec -- go version
