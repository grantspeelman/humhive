# 14. Claude learns the rules from the MCP server and one skill

Date: 13 Dec 2026

## Status

Accepted

## Context

Claude builds the app and deploys it through the local MCP server ([ADR 0012](0012-one-binary-store-and-local-mcp-server-for-now.md)), so it has to know the store's rules: one self-contained HTML file with no requests to other sites, data in `localStorage`, and a `<title>`. The risk is that Claude doesn't call the tools, or builds apps that break the rules (several files, outside requests). The full build skill and starter HTML file, from the packaging spike's findings, are not written yet ([draft rules](../spike-findings.md#build-skill-rules)).

## Decision

Claude learns the rules from the MCP server's instructions and tool descriptions, plus one minimal `SKILL.md` ([D5](../../plans/first-workflow-skeleton.md#decisions)).

The skill ([D36](../../plans/first-workflow-skeleton.md#decisions)): `internal/install/skill/SKILL.md`, embedded in the binary with `go:embed` (`install.Skill`) and written by `humhive install` to `$CLAUDE_CONFIG_DIR/skills/humhive/SKILL.md` (else `~/.claude/skills/humhive/SKILL.md`), replacing the old one on each run. Its frontmatter is `name: humhive` and a description that loads it when the user asks to build an app, put one on their phone, or change, fix or remove one. The body is the build rules, in line with the MCP instructions, which keep the details: one self-contained HTML file with no requests to other sites, data in `localStorage`, a `<title>`; write it to disk and call `deploy_app` with the absolute path; update an app with its slug (from the deploy reply or `list_apps`), never without it; `remove_app` only when the user asks; after every deploy, include the reply's message for the user in the answer exactly as it is (the link, the QR code in its code block and the store page's address), as the user doesn't see tool output, only the answer, and never redraw or draw a QR code. A test checks the frontmatter and these rules (D36).

**Chosen over:** MCP instructions only; a Claude Code plugin (D5). A skill file beside the binary; a longer skill repeating the MCP instructions (D36).

## Consequences

The MCP instructions and `deploy_app` errors say exactly what to fix when Claude breaks a rule. The skill reduces failed checks and questions; it is not trusted. The store checks every upload the same way, however it was built.

The rules are in two places, so the skill has to stay in line with the MCP instructions; its test checks the frontmatter and the rules. How the deploy reply is pasted into Claude's answer is in [ADR 0021](0021-mcp-tools-reply-with-text-only.md). `humhive install` writes the skill ([ADR 0015](0015-humhive-install-sets-up-a-systemd-user-service.md)).

The skill is minimal: the full build skill and starter HTML file are still to write. How a non-technical user adds the skill to claude.ai, and whether other assistants get an equivalent, is still open.

## Source

[The first workflow plan](../../plans/first-workflow-skeleton.md#decisions), D5 and D36; BRAINSTORM.md, decisions table, rows "How the assistant deploys" (its D5 part) and "The skill".
