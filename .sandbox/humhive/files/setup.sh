#!/usr/bin/env bash
# Lifecycle startup hook: runs on every sandbox start (create, restart, daemon
# restart, host reboot), as the agent user, alongside the agent, which doesn't
# wait for it. So everything here is idempotent, cheap when nothing changed,
# and safe to run twice at once (the agent or the smoke test may run it too).
#   • Dependencies: installed with the lockfile-respecting command, skipped
#     while the lockfiles hash to what the last good install recorded.
#   • Playwright: mise installs Node and the Playwright package (mise.toml);
#     this links the package into the agent's home, where Node looks for it,
#     and installs Chromium from zips baked into the image (offline).
# Output goes to /var/log/sbx-kit-startup.log inside the sandbox.
#
# Baked into the kit's image (an edit takes a new sandbox); it reads the
# repo's lockfiles from the workspace.
set -euo pipefail

log() { echo "sbx-setup: $*"; }

lib=/usr/local/libexec/sbx-humhive
ws="${1:-${WORKSPACE_DIR:-}}"
if [ -z "$ws" ]; then
    log "no workspace (WORKSPACE_DIR unset); nothing to set up"
    exit 0
fi

# WORKSPACE_DIR can be set before the clone is ready, so wait for it.
for _ in $(seq 1 120); do
    git -C "$ws" rev-parse --is-inside-work-tree >/dev/null 2>&1 && break
    sleep 1
done
if ! git -C "$ws" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    log "$ws isn't a git checkout after 120s; skipping setup"
    exit 1
fi
cd "$ws"

state="${XDG_STATE_HOME:-$HOME/.local/state}/sbx-humhive"
mkdir -p "$state"
# One run at a time; a second waits for the first.
if command -v flock >/dev/null 2>&1; then
    exec 9>"$state/lock"
    flock 9
else
    log "flock not found; not locking against a concurrent run"
fi

status=0

# ---- Dependencies --------------------------------------------------------
# With deps_lockfiles set, define two functions as well:
#   deps_lockfiles  files whose content decides whether to reinstall
#   deps_ready      true when the install output is present, so a deleted
#                   node_modules or .venv is reinstalled even if the hash matches
#   deps_install    the lockfile-respecting install command

# agent-apropos, Flutter, Go, jscpd, lefthook, Node, Playwright and Ruby come from
# mise.toml, installed through mise at the exact versions and checksums in
# mise.lock (--locked refuses anything not in it). mise.lock also pins a digest of
# .mise/locks/, which holds the npm integrity hashes for jscpd and Playwright. The root
# Go module's dependencies (and its tools, gqlgen and gobco) come from go.mod,
# checked against go.sum, the store page's Dart packages from
# frontend/pubspec.lock, checked against the hashes in it, and the
# end-to-end tests' npm packages (@playwright/test) from
# e2e/package-lock.json, checked against its integrity hashes. An older
# checkout without e2e/ (before the end-to-end tests) skips that part.
# Flutter publishes no Linux arm64 SDK, so mise.toml installs it on linux/x64
# only; on arm64 the Flutter steps are skipped.
deps_lockfiles=(mise.toml mise.lock .mise/locks/*/*/aube-lock.yaml go.mod go.sum frontend/pubspec.lock)
has_e2e() { [ -f e2e/package-lock.json ]; }
if has_e2e; then deps_lockfiles+=(e2e/package-lock.json); fi
has_flutter() { [ "$(uname -m)" = x86_64 ]; }
deps_ready() {
    local t
    for t in agent-apropos go jscpd lefthook node playwright ruby rake; do mise which "$t" >/dev/null 2>&1 || return 1; done
    # The root Go module's dependencies are all in the module cache: with the
    # network off, go mod download succeeds only then (and quickly), so a
    # cleared cache means a reinstall.
    GOPROXY=off mise exec -- go mod download >/dev/null 2>&1 || return 1
    # The store page's Dart packages are all in the pub cache: offline,
    # flutter pub get succeeds only then, so a cleared cache means a
    # reinstall, as for Go above.
    if has_flutter; then
        mise which flutter >/dev/null 2>&1 || return 1
        (cd frontend && mise exec -- flutter pub get --offline --enforce-lockfile) >/dev/null 2>&1 || return 1
    fi
    # The end-to-end tests' packages are installed; a deleted
    # e2e/node_modules means a reinstall.
    if has_e2e; then
        [ -f e2e/node_modules/@playwright/test/package.json ] || return 1
    fi
}
deps_install() {
    # mise refuses a config it hasn't been told to trust.
    mise trust --quiet mise.toml || return 1
    mise install --locked --yes || return 1
    # The git hooks (gofmt -w and go vet on staged files),
    # installed from the checked-out branch's lefthook.yml. They live in this
    # sandbox's .git/hooks and so only run here, not on your host. Rewrites
    # .git/hooks only, and does the same thing every time it runs.
    lefthook install || return 1
    # The root Go module's dependencies, from proxy.golang.org, checked
    # against go.sum (and sum.golang.org for any go.sum lacks). Into Go's
    # module cache, so builds, tests and `go tool` work offline after.
    # spikes/packaging has no Go dependencies (no go.sum).
    mise exec -- go mod download || return 1
    if has_flutter; then
        # Flutter and Dart would send usage reports to Google Analytics,
        # which the network policy blocks anyway; turn them off.
        mise exec -- flutter config --no-analytics >/dev/null || return 1
        mise exec -- dart --disable-analytics >/dev/null || return 1
        # The store page's Dart packages, from pub.dev, checked against the
        # hashes in frontend/pubspec.lock (--enforce-lockfile refuses any
        # change to it). Into the pub cache, so builds and tests work offline.
        (cd frontend && mise exec -- flutter pub get --enforce-lockfile) || return 1
    fi
    # The end-to-end tests' @playwright/test (rake e2e), from
    # registry.npmjs.org, checked against e2e/package-lock.json. No install
    # scripts; it uses the Chromium installed below.
    if has_e2e; then
        (cd e2e && mise exec -- npm ci --ignore-scripts --no-audit --no-fund) || return 1
    fi
}

# Node finds modules in ~/.node_modules, so link mise's Playwright package
# there rather than depend on environment variables that may not reach every
# shell. A real directory already there (the user's own install) is left alone.
link_playwright() {
    local target link="$HOME/.node_modules"
    target="$(mise where npm:playwright 2>/dev/null || true)"
    [ -n "$target" ] && target="$target/node_modules"
    [ -n "$target" ] && [ -d "$target" ] || { log "mise's playwright package is missing ($target)"; status=1; return; }
    mkdir -p "$(dirname "$link")"
    if [ -L "$link" ] || [ ! -e "$link" ]; then
        ln -sfn "$target" "$link"
    else
        log "$link exists and isn't a link; leaving it"
    fi
}

# Chromium, ffmpeg and the headless shell go to ~/.cache/ms-playwright, where
# Playwright looks by default. The zips were downloaded and checked when the
# image was built (see the dockerfile); there is no network here.
# install-browsers.sh checks them again against the hashes in the overlay and
# installs from them. Redone when those hashes, the script, or the Playwright
# or Node pin change, or the directory is gone.
install_browsers() {
    local arch inputs pwdir="$lib/playwright" cache=/usr/local/share/sbx-humhive/browser-cache dest="$HOME/.cache/ms-playwright" hash pins stamp="$state/browsers.sha256"
    case "$(uname -m)" in
        x86_64) arch=amd64 ;;
        aarch64|arm64) arch=arm64 ;;
        *) log "unsupported architecture $(uname -m) for Chromium"; status=1; return ;;
    esac
    # An older kit linked this to the overlay; a dangling link would defeat mkdir.
    if [ -L "$dest" ] && [ ! -e "$dest" ]; then rm -f "$dest"; fi
    if [ -L "$dest" ]; then
        log "$dest is a link; leaving it"
        return
    fi
    # Only what decides the browsers: this arch's hashes, the script, and the
    # Playwright and Node pins. Not all of mise.lock, so bumping Go or lefthook
    # doesn't re-download the browsers.
    pins="$(grep -E '^(node|"npm:playwright") *=' mise.toml || true)"
    [ -n "$pins" ] || log "warning: no node or npm:playwright pin line found in mise.toml; the browser stamp relies on the other inputs"
    # cat first, on its own, so a missing input fails here instead of being
    # hashed away inside a pipeline.
    if ! inputs="$(cat "$pwdir/browsers-$arch.sha256" "$pwdir/install-browsers.sh")"; then
        log "cannot read the browser pins or install script in $pwdir; Chromium not installed"
        status=1
        return
    fi
    hash="$(printf '%s\n%s\n' "$inputs" "$pins" | sha256sum | cut -d' ' -f1)"
    if [ "$(cat "$stamp" 2>/dev/null || true)" = "$hash" ] && [ -d "$dest" ] && [ -n "$(ls -A "$dest" 2>/dev/null)" ]; then
        log "Chromium up to date"
        return
    fi
    mkdir -p "$dest"
    # 9>&-: children the install leaves running mustn't hold the lock.
    if mise exec -- "$pwdir/install-browsers.sh" install "$arch" "$cache" "$dest" 9>&-; then
        printf '%s\n' "$hash" > "$stamp.tmp" && mv "$stamp.tmp" "$stamp"
        log "Chromium installed"
    else
        rm -f "$stamp"
        log "Chromium install failed"
        status=1
    fi
}

missing=()
for f in "${deps_lockfiles[@]}"; do [ -f "$f" ] || missing+=("$f"); done
if [ ${#missing[@]} -gt 0 ]; then
    log "lockfile missing: ${missing[*]}; dependencies not installed"
    status=1
elif [ ${#deps_lockfiles[@]} -gt 0 ]; then
    if ! sums="$(sha256sum "${deps_lockfiles[@]}")"; then
        log "cannot read a lockfile (${deps_lockfiles[*]}); dependencies not installed"
        status=1
    else
        hash="$(printf '%s\n' "$sums" | sha256sum | cut -d' ' -f1)"
        stamp="$state/deps.sha256"
        if [ "$(cat "$stamp" 2>/dev/null || true)" = "$hash" ] && deps_ready; then
            log "dependencies up to date"
        # 9>&-: children the install leaves running mustn't hold the lock.
        elif deps_install 9>&-; then
            printf '%s\n' "$hash" > "$stamp.tmp" && mv "$stamp.tmp" "$stamp"
            log "dependencies installed"
        else
            rm -f "$stamp"
            log "dependency install failed"
            status=1
        fi
    fi
fi

# Needs the mise install above; skipped when that failed.
if [ "$status" = 0 ]; then
    link_playwright
    install_browsers
fi

exit "$status"
