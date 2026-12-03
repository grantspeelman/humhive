#!/bin/bash
# Installs the toolchain pinned in mise.toml for Claude Code cloud sessions.
set -euo pipefail

if [ "${CLAUDE_CODE_REMOTE:-}" != "true" ]; then
  exit 0
fi

cd "${CLAUDE_PROJECT_DIR:-.}"

# mise itself comes from npm, because mise.run and GitHub downloads are not
# reachable from cloud sessions. Go is downloaded from dl.google.com.
if ! command -v mise >/dev/null; then
  npm install -g @jdxcode/mise
fi

mise trust --quiet mise.toml

# Run the install only if a listed file has changed since it last succeeded.
# The hash file lives in mise's data directory, so it disappears with the tools.
data_dir="${MISE_DATA_DIR:-$HOME/.local/share/mise}"
hashes="$data_dir/.snugcubby-session-start.sha256"
if ! sha256sum --check --status "$hashes" 2>/dev/null; then
  rm -f "$hashes"
  mise install
  mkdir -p "$data_dir"
  sha256sum "$PWD/.claude/hooks/session-start.sh" "$PWD/mise.toml" > "$hashes"
fi

# Install the git hooks from lefthook.yml. Each session starts from a fresh
# clone, so this runs every time; it is quick.
"$data_dir/shims/lefthook" install

# Put the pinned tools ahead of the system ones for the whole session.
if [ -n "${CLAUDE_ENV_FILE:-}" ]; then
  echo "export PATH=\"$data_dir/shims:\$PATH\"" >> "$CLAUDE_ENV_FILE"
fi
