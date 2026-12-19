# 15. `humhive install` sets up a systemd user service

Date: 13 Dec 2026

## Status

Accepted

## Context

The first platform is Linux (Omarchy) with Claude Code (first plan D1). The store's backend runs as a service that starts at login (a systemd user service on Linux, a startup task on Windows), so apps stay online when the window is closed. Installing has to set up three things: that service, the MCP server's registration with Claude Code ([ADR 0012](0012-one-binary-store-and-local-mcp-server-for-now.md)) and the skill ([ADR 0014](0014-claude-learns-the-rules-from-the-mcp-server-and-one-skill.md)).

## Decision

Build with `rake build`, then run `humhive install` as the user: it copies the binary to `~/.local/bin/humhive`, registers the MCP server with Claude Code for the user (`claude mcp add --scope user`), writes the skill and sets up `humhive.service`, a systemd user service for `humhive serve` that restarts 10 seconds after a failure. Running it again upgrades. The first run shows the Tailscale login link. [D6](../../plans/first-workflow-skeleton.md#decisions) first had `go build`; `rake build` also builds the store page into the binary ([ADR 0017](0017-the-store-page-is-a-flutter-web-build.md)).

How it works ([D35](../../plans/first-workflow-skeleton.md#decisions)): `internal/install`, behind ports with real adapters and fakes: `Files` (`OSFiles`; tests wrap it to fail one operation), `Commands` for `claude` and `systemctl` (`ExecCommands`; `fake.Commands` records command lines and answers from a script), and `Getenv`, `Executable` (`os.Executable`, symlinks resolved), `UID` and `Sleep`. It refuses to run as root ("run humhive install as yourself, not with sudo"). Before changing anything it finds `claude` (on PATH, else an executable `~/.local/bin/claude`, else `$CLAUDE_CONFIG_DIR/local/claude` when that's set, else `~/.claude/local/claude`, and runs that path) and `systemctl`. Then, stopping at the first failure with the step and what to do (exit 1):

- it copies the running binary to `~/.local/bin/humhive` (0755) unless it's running from there;
- runs `claude mcp remove --scope user humhive` (which fails when there's none, so its error is only reported with the add's) and `claude mcp add --scope user humhive -- <abs path> mcp`;
- writes the skill (D36);
- writes `humhive.service` to `$XDG_CONFIG_HOME/systemd/user` (else `~/.config`) with `Type=exec`, `Environment=` lines for `XDG_DATA_HOME` and `XDG_STATE_HOME` when they're set to absolute paths (so the service uses the same data and tailnet state as running it by hand), `ExecStart="<abs path>" serve` (quoted, `%` and `$` escaped), `Restart=on-failure`, `RestartSec=10s` (D24) and `WantedBy=default.target`;
- runs `systemctl --user daemon-reload`, `enable` and `restart` (so an upgrade runs the new binary);
- and after 2s checks `systemctl --user is-active`, failing with a pointer to `journalctl --user -u humhive` and a question about another `humhive serve` on port 4747.

Files are written to a new randomly named temp file (`O_EXCL`), synced and renamed into place, and the directory synced, so a re-run is a safe upgrade. The next steps give the store at `http://localhost:4747`, the Tailscale login link (the "Log in to Tailscale" link at the top of the store page, D39, and also in `journalctl --user -u humhive -f`), a new Claude Code session, that a registration added by hand to a project needs `claude mcp remove humhive` there, and a note when `~/.local/bin` isn't on PATH. The next steps, the MCP no-link reply and instructions, and the skill point to the store page's login link, keeping the service log as the fallback. No lingering, so the service runs while the user is logged in.

**Chosen over:** manual steps in a README; a curl install script (D6). Failing late when Claude Code is missing; skipping the MCP step; `systemctl start` (an upgrade would keep the old binary running); trusting `restart`'s exit code alone; `claude mcp get` to check first (it connects to the server) (D35).

## Consequences

Without lingering, the store, and so every app, is up only while the user is logged in.

`humhive serve` exits when the tailnet fails (D24), so the unit's 10-second restart delay keeps a failing tailnet from making a fast restart loop.

This covers Linux only. Windows needs its own install: a signed installer, so SmartScreen doesn't warn, and a tray app or startup task in place of the systemd user service.

## Source

[The first workflow plan](../../plans/first-workflow-skeleton.md#decisions), D6 and D35; BRAINSTORM.md, decisions table, row "Install" (its D6 and D35 parts).
