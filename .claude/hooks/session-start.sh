#!/bin/bash
# Installs the toolchain pinned in mise.toml and the gps-skills and agent-apropos
# plugins for Claude Code cloud sessions.
set -euo pipefail

if [ "${CLAUDE_CODE_REMOTE:-}" != "true" ]; then
  exit 0
fi

cd "${CLAUDE_PROJECT_DIR:?}"

# Install mise with its official installer (into ~/.local/bin) if it is missing.
# Pinning the version skips the installer's release index on mise.jdx.dev, and
# the download comes from GitHub; the installer checks its SHA-256 checksum.
mise_version=2026.12.2
export PATH="$HOME/.local/bin:$PATH"
if ! command -v mise >/dev/null; then
  curl -fsSL https://mise.run | MISE_VERSION="$mise_version" MISE_INSTALL_FROM_GITHUB=1 sh
fi

# Put mise and its shims on PATH for the whole session, once. Done before the
# installs, so a failed install still leaves mise usable for fixing it.
if [ -n "${CLAUDE_ENV_FILE:-}" ]; then
  for line in "export PATH=\"$HOME/.local/bin:\$PATH\"" "$(mise activate bash --shims)"; do
    grep -qxF "$line" "$CLAUDE_ENV_FILE" 2>/dev/null || echo "$line" >> "$CLAUDE_ENV_FILE"
  done
fi

# Keep going after a failure so every step gets a chance, then report it.
status=0
fail() {
  echo "session-start: $1" >&2
  status=1
}

# Cloud sessions don't install the plugins that settings.json enables, so install
# gps-skills and agent-apropos (skills for writing conventions) here. User scope
# keeps the committed project settings unchanged, and --marketplace adds the
# marketplace first when it is missing.
claude plugin install gps-skills --marketplace grantspeelman/skills --scope user ||
  fail "gps-skills plugin install failed"
claude plugin install agent-apropos --marketplace NEXL-LTS/agent-apropos --scope user ||
  fail "agent-apropos plugin install failed"

# mise install runs every time. It is quick and needs no network when the tools
# are already installed; on a fresh clone it downloads agent-apropos, Flutter
# (about 1 GB, a few minutes to unpack), Go, lefthook, Node, Playwright and
# Ruby (for the Rake tasks), which takes longer.
mise trust --quiet mise.toml || fail "mise trust failed"
mise install || fail "mise install failed; run 'mise install' to see why"

# Hooks inherit Claude's own PATH, not CLAUDE_ENV_FILE's, so link the binary
# into ~/.local/bin (on that PATH), for the convention hooks in settings.json.
aa=$(mise which agent-apropos) && mkdir -p "$HOME/.local/bin" &&
  ln -sf "$aa" "$HOME/.local/bin/agent-apropos" ||
  fail "agent-apropos link failed; the convention hooks won't run"

# Each session starts from a fresh clone, so the git hooks are installed every time.
# `mise which` works even when another tool failed to install, unlike `mise exec`.
lefthook=$(mise which lefthook) && "$lefthook" install ||
  fail "lefthook install failed; git hooks are not set up"

exit "$status"
