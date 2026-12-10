#!/usr/bin/env bash
# Lifecycle startup hook: runs on every sandbox start (create, restart, daemon
# restart, host reboot), as the agent user, alongside the agent, which doesn't
# wait for it. So everything here is idempotent, cheap when nothing changed,
# and safe to run twice at once (the agent or the smoke test may run it too).
#   • Dependencies: installed with the lockfile-respecting command, skipped
#     while the lockfiles hash to what the last good install recorded.
#   • Playwright: the overlay carries Node, Playwright and Chromium; this links
#     them into the agent's home, where Node and Playwright look for them.
# Output goes to /var/log/sbx-kit-startup.log inside the sandbox.
#
# Baked into the kit's image (an edit takes a new sandbox); it reads the
# repo's lockfiles from the workspace.
set -euo pipefail

log() { echo "sbx-setup: $*"; }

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

# Go and lefthook come from mise.toml, installed through mise at the exact
# versions and checksums in mise.lock (--locked refuses anything not in it).
deps_lockfiles=(mise.toml mise.lock)
deps_ready() { mise which go >/dev/null 2>&1 && mise which lefthook >/dev/null 2>&1; }
deps_install() {
    # mise refuses a config it hasn't been told to trust.
    mise trust --quiet mise.toml || return 1
    mise install --locked --yes || return 1
    # The git hooks (gofmt, go vet on staged files). Rewrites .git/hooks only,
    # and does the same thing every time it runs.
    lefthook install || return 1
}
# spikes/packaging has no Go dependencies (no go.sum), so there is no
# `go mod download`. No lockfile for Playwright in the repo either: the overlay
# carries it, pinned (see the dockerfile).

# Playwright lives in the overlay (/opt/playwright, /opt/playwright-browsers).
# Node finds modules in ~/.node_modules and Playwright finds browsers in
# ~/.cache/ms-playwright, so link those rather than depend on environment
# variables that may not reach every shell. A real directory already there
# (the user's own install) is left alone.
link_playwright() {
    local pw
    for pw in /opt/playwright/node_modules:"$HOME/.node_modules" \
              /opt/playwright-browsers:"$HOME/.cache/ms-playwright"; do
        local target="${pw%%:*}" link="${pw#*:}"
        [ -d "$target" ] || { log "$target missing from the overlay"; status=1; continue; }
        mkdir -p "$(dirname "$link")"
        if [ -L "$link" ] || [ ! -e "$link" ]; then
            ln -sfn "$target" "$link"
        else
            log "$link exists and isn't a link; leaving it"
        fi
    done
}
link_playwright

missing=()
for f in "${deps_lockfiles[@]}"; do [ -f "$f" ] || missing+=("$f"); done
if [ ${#missing[@]} -gt 0 ]; then
    log "lockfile missing: ${missing[*]}; dependencies not installed"
    status=1
elif [ ${#deps_lockfiles[@]} -gt 0 ]; then
    hash="$(sha256sum "${deps_lockfiles[@]}" | sha256sum | cut -d' ' -f1)"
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

exit "$status"
