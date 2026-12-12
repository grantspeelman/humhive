#!/usr/bin/env bash
# Checks that the sandbox environment is fit for humhive. Run it from the
# workspace root, inside the sandbox:
#   sbx exec <sandbox> bash -c 'cd "$WORKSPACE_DIR" && .sandbox/smoke-test.sh'
# CI (.github/workflows/sbx-ci.yml) runs it in plain Docker, on Docker's shell
# workload with this kit's overlay copied on top, so the checks that need a
# real sandbox (network policy, SSH agent) only run where
# IS_SANDBOX=1.
set -euo pipefail

fail() { echo "FAIL: $*" >&2; exit 1; }
pass() { echo "ok - $*"; }
skip() { echo "skip - $*"; }
in_sandbox() { [ "${IS_SANDBOX:-}" = 1 ]; }

lib=/usr/local/libexec/sbx-humhive
[ -x "$lib/setup.sh" ] || fail "the kit's overlay isn't installed ($lib/setup.sh missing)"
pass "kit overlay installed"

echo "# git over HTTPS"
[ "$(git ls-remote --get-url git@github.com:octo/repo.git)" = https://github.com/octo/repo.git ] \
    || fail "git doesn't rewrite GitHub SSH remotes to HTTPS"
pass "GitHub SSH remotes go over HTTPS"
cred="$(printf 'protocol=https\nhost=github.com\n\n' | GIT_TERMINAL_PROMPT=0 git credential fill 2>/dev/null || true)"
grep -qx 'username=x-access-token' <<<"$cred" || fail "git has no credential helper for github.com"
pass "git has the proxy-managed credential helper for github.com"
if [ -n "$(git config user.name || true)" ] && [ -n "$(git config user.email || true)" ]; then
    pass "git identity set ($(git config user.name))"
elif in_sandbox; then
    fail "no git user.name/user.email (commits would be agent@...docker.internal). Set your host's git identity and recreate, or from the host: sbx exec <sandbox> git config --global user.name 'Your Name'; sbx exec <sandbox> git config --global user.email you@example.com"
else
    skip "git identity (not set here; sbx supplies it inside a sandbox)"
fi

echo "# pager"
[ "$(command -v pager)" = /usr/local/bin/pager ] || fail "the kit's pager isn't first on PATH ($(command -v pager || echo none))"
[ "$(printf 'x\n' | pager)" = x ] || fail "pager doesn't run"
pass "pager runs"
git_pager="$(git var GIT_PAGER)" || fail "git var GIT_PAGER failed"
# git runs its pager through the shell.
[ "$(printf 'x\n' | sh -c "$git_pager")" = x ] || fail "git's pager ($git_pager) doesn't run; check GIT_PAGER, PAGER and core.pager"
pass "git's pager ($git_pager) runs"

echo "# dependency setup"
"$lib/setup.sh" "$PWD" || fail "setup.sh failed"
pass "setup.sh ran"
"$lib/setup.sh" "$PWD" > /tmp/sbx-setup-again.log 2>&1 || { cat /tmp/sbx-setup-again.log >&2; fail "setup.sh failed on a second run"; }
if grep -q 'dependencies installed' /tmp/sbx-setup-again.log; then
    cat /tmp/sbx-setup-again.log >&2; fail "setup.sh reinstalled dependencies with nothing changed"
fi
pass "setup.sh is idempotent"

echo "# project"
# Expected versions come from their source of truth: mise.toml for Go and
# lefthook, Node and Playwright.
mise_pin() { sed -n "s/^$1 *= *\"\\(.*\\)\"/\\1/p" mise.toml; }
want_go="$(mise_pin go)"; want_lefthook="$(mise_pin lefthook)"
want_node="$(mise_pin node)"
want_pw="$(sed -n 's/^"npm:playwright" *= *"\(.*\)"/\1/p' mise.toml)"
[ -n "$want_go" ] && [ -n "$want_lefthook" ] && [ -n "$want_node" ] && [ -n "$want_pw" ] \
    || fail "couldn't read the pinned versions (go='$want_go' lefthook='$want_lefthook' node='$want_node' playwright='$want_pw')"

[ "$(go version | awk '{print $3}')" = "go$want_go" ] || fail "go is '$(go version 2>&1)', want go$want_go (mise.toml)"
pass "go $want_go"
[ "$(lefthook version)" = "$want_lefthook" ] || fail "lefthook is '$(lefthook version 2>&1)', want $want_lefthook (mise.toml)"
pass "lefthook $want_lefthook"
[ "$(node --version)" = "v$want_node" ] || fail "node is '$(node --version 2>&1)', want v$want_node"
pass "node $want_node"

# Playwright from the overlay, as the spike scripts load it, and its Chromium.
got_pw="$(node -p "require('playwright/package.json').version")" || fail "require('playwright') doesn't resolve"
[ "$got_pw" = "$want_pw" ] || fail "playwright is $got_pw, want $want_pw"
pass "playwright $want_pw"
# The zips baked into the image at build time, and the browsers installed
# from them (setup.sh above; there is no network at start).
cache=/usr/local/share/sbx-humhive/browser-cache
[ -n "$(find "$cache/builds" -name '*.zip' 2>/dev/null)" ] || fail "the baked browser cache $cache has no zips"
pass "baked browser zips present"
for b in chromium chromium_headless_shell ffmpeg; do
    compgen -G "$HOME/.cache/ms-playwright/$b-*" >/dev/null || fail "$b isn't installed in ~/.cache/ms-playwright"
done
pass "Chromium, headless shell and ffmpeg installed"
# Both browsers: the spike scripts use full Chromium in new headless mode
# (channel 'chromium'); the default headless launch uses the headless shell.
node -e '
const { chromium } = require("playwright");
(async () => {
  for (const opts of [{}, { channel: "chromium" }]) {
    const b = await chromium.launch(opts);
    const p = await b.newPage();
    await p.goto("data:text/html,<title>ok</title>");
    if ((await p.title()) !== "ok") throw new Error("page did not load");
    console.log("  " + (opts.channel || "headless shell") + " " + b.version());
    await b.close();
  }
})().catch((e) => { console.error(e); process.exit(1); });
' || fail "Chromium doesn't launch headless"
pass "Chromium launches headless"

# The packaging spike's Go server builds and vets (it has no dependencies).
(cd spikes/packaging && go vet ./... && go build -o /dev/null .) || fail "spikes/packaging doesn't vet and build"
pass "spikes/packaging vets and builds"
[ -x .git/hooks/pre-commit ] && grep -q lefthook .git/hooks/pre-commit || fail "lefthook's git hooks aren't installed"
pass "git hooks installed"

echo "# sandbox boundary"
if in_sandbox; then
    [ -z "${SSH_AUTH_SOCK:-}" ] || fail "an SSH agent is forwarded (SSH_AUTH_SOCK=$SSH_AUTH_SOCK)"
    pass "no SSH agent"
    # The proxy answers a blocked host with HTTP 403, which curl -f treats as
    # a failure, so a 403 and a refused connection both count as blocked.
    if curl -fsS --max-time 15 -o /dev/null https://example.com/ 2>/dev/null; then
        fail "example.com is reachable: is the host-wide policy deny-all? (sbx policy ls)"
    fi
    pass "a host outside the allowlist is blocked"
else
    skip "SSH agent and network policy (not in a sandbox)"
fi

echo "all smoke tests passed"
