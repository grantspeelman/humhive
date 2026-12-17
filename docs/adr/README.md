# Architecture decision records

An architecture decision record (ADR) holds one decision about Humhive's architecture: why it was needed, what was chosen and over what, and what follows from it. Each ADR uses the [template](template.md): the Nygard layout (Status, Context, Decision, Consequences) plus a "Chosen over" line and a Source.

## When to write one

Write an ADR when a decision shapes the store's structure, its interfaces, its security, or picks a technology that is hard to undo. Smaller implementation choices stay as D-numbers in their plan.

## Statuses

- **Proposed:** written down but not agreed yet, for example while a spike decides between candidates.
- **Accepted:** agreed. An accepted ADR is not edited after that.
- **Superseded by NNNN:** a later ADR replaced it. The status links to the new ADR.
- **To be written** (in the list below only): a listed ADR whose text still sits in its source, a BRAINSTORM row or a plan's D-number. Later slices write it.

## Superseding an ADR

To change an accepted decision, write a new ADR with the next free number. It says which ADR it supersedes. Then change the old ADR's status to "Superseded by NNNN", with a link to the new ADR, and leave the rest of it alone.

A "for now" decision is an ADR too. It names the ADR that will supersede it, and it is marked Superseded only when the change that replaces it is built.

These changes to an accepted ADR don't count as edits: repairing a link whose target moved, turning a plain-text section name or step number into a link to its new home, and marking it Superseded.

Until slice S5 of [the split plan](../../plans/split-brainstorm-into-docs.md) merges, its slices S3 and S4 may still add a D-decision that folds into an ADR written in S2.

## Numbering

Files are named `NNNN-kebab-title.md`. The first list below is numbered in the order the decisions were made, and each ADR keeps its original decision date. Within one day, an ADR from a plan's D-number is placed by that D-number (the first plan, then the family plan); ADRs from BRAINSTORM rows alone come before them, in table order. An ADR added later takes the next free number, whatever its date. Add every new ADR to the list.

## The list

ADRs not yet written have no link. Their text is still in their source until it moves.

| # | Title | Date | Status | Source |
| --- | --- | --- | --- | --- |
| 0001 | One store per household | 3 Dec 2026 | To be written | BRAINSTORM row "Who owns a store" |
| 0002 | Version 1 hosts static HTML apps only | 3 Dec 2026 | To be written | BRAINSTORM row "v1 scope" |
| 0003 | Tailscale built into the store with tsnet | 3 Dec 2026 | To be written | BRAINSTORM row "Tailscale on the host" |
| 0004 | Each app has its own HTTPS names | 3 Dec 2026 | To be written | BRAINSTORM row "App addresses" (how: 0033) |
| 0005 | Allow only measured CDN libraries | 3 Dec 2026 | To be written | BRAINSTORM row "CDN allowlist" |
| 0006 | App data stays in browser storage | 3 Dec 2026 | To be written | BRAINSTORM row "App data" |
| 0007 | No public deploy endpoint | 3 Dec 2026 | To be written | BRAINSTORM row "Deploy paths" |
| 0008 | Backups are saved through the wrapper | 9 Dec 2026 | To be written | BRAINSTORM row "Backup and restore" |
| 0009 | Flag the leaks the CSP and sandbox can't block | 9 Dec 2026 | To be written | BRAINSTORM row "Leaks the CSP and sandbox cannot block" |
| [0010](0010-separate-wrapper-and-frame-origins.md) | Separate wrapper and frame origins per app (setup b) | 9 Dec 2026 | Accepted | BRAINSTORM row "App frame setup" |
| 0011 | Hash-based script-src for inline scripts | 9 Dec 2026 | To be written | BRAINSTORM row "Inline scripts in apps" |
| 0012 | Accept tailnet-wide cookies, with mitigations | 9 Dec 2026 | To be written | BRAINSTORM row "Cookies" |
| 0013 | App frame sandbox tokens | 9 Dec 2026 | To be written | BRAINSTORM row "App frame sandbox tokens" |
| 0014 | Offline: cache first, then refresh | 9 Dec 2026 | To be written | BRAINSTORM row "Offline caching" |
| 0015 | One binary: the store and a local MCP server, on the Claude Code machine, for now | 13 Dec 2026 | To be written | First plan D2 + D11; BRAINSTORM rows "Where the store runs", "How the assistant deploys" (its D11 part) |
| [0016](0016-one-tsnet-node-and-one-origin-for-now.md) | Apps are reached through one tsnet node and one origin, for now | 13 Dec 2026 | Accepted (for now: 0031 will supersede it, 0033 says how) | First plan D3 + D13; BRAINSTORM row "How apps are reached, for now" |
| 0017 | The store serves an app as uploaded, adding only a manifest and icon, for now | 13 Dec 2026 | To be written (for now; the target is 0010, 0011, 0014) | First plan D4; BRAINSTORM row "What the store does to an app, for now" (D15 stays) |
| 0018 | Claude learns the rules from the MCP server and one skill | 13 Dec 2026 | To be written | First plan D5 + D36; BRAINSTORM rows "How the assistant deploys" (D5 part), "The skill" |
| 0019 | `humhive install` sets up a systemd user service | 13 Dec 2026 | To be written | First plan D6 + D35; BRAINSTORM row "Install" (D6, D35 parts) |
| 0020 | The code bar: one GraphQL schema, ports with fakes, godog, 100% coverage | 13 Dec 2026 | To be written | First plan D7 (D14 stays); BRAINSTORM row "Code bar" |
| 0021 | The store page is a Flutter web build embedded in the store | 13 Dec 2026 | To be written | First plan D8 + D27; BRAINSTORM rows "Frontend", "Install" (D27 part) |
| 0022 | `localhost` and tailnet callers are the owner, for now | 13 Dec 2026 | To be written (for now: 0032 will supersede it) | First plan D10; BRAINSTORM row "Who callers are" |
| 0023 | Apps are identified by a slug from their title | 13 Dec 2026 | To be written | First plan D12 + D31 + D33 (D17 stays); BRAINSTORM row "App identity" |
| 0024 | The store sends no logs to Tailscale | 13 Dec 2026 | To be written | First plan D26 |
| 0025 | Updates keep old versions; removing deletes them | 14 Dec 2026 | To be written | First plan D30 + D32 |
| 0026 | The store page loads code and fonts only from the store | 15 Dec 2026 | To be written | First plan D28 |
| [0027](0027-mcp-tools-reply-with-text-only.md) | MCP tools reply with text only | 16 Dec 2026 | Accepted | First plan D38 + D37; BRAINSTORM row "MCP replies" |
| 0028 | Family members open apps and deploy their own | 16 Dec 2026 | To be written | Family plan D1 |
| 0029 | Family join the owner's tailnet | 16 Dec 2026 | To be written | Family plan D4 |
| 0030 | The person who deploys an app owns it; Just me by default | 16 Dec 2026 | To be written | Family plan D5 + D10 |
| 0031 | Each app is served on its future frame name | 16 Dec 2026 | To be written (will supersede 0016) | Family plan D7 |
| 0032 | Callers are identified by listener and WhoIs, and the store enforces sharing | 16 Dec 2026 | To be written (will supersede 0022) | Family plan D8 + D9 |
| 0033 | How per-app names work | 16 Dec 2026 | To be written (Proposed, listing the candidates) | Family plan D11 |

"First plan" is [the first workflow plan](../../plans/first-workflow-skeleton.md) and "family plan" is [the family security plan](../../plans/family-security-layers.md). A "+" joins D-numbers that fold into one ADR. BRAINSTORM rows are rows of the decisions table in BRAINSTORM.md, named in plain text because that file is going away.

These decisions are not architecture and keep their D-numbers, or move to the first plan as scope:

- First plan: D1 (first platform and client: scope), D9 (when the first build is done: scope), D14 (layout and defaults), D15 (manifest names), D16 (branch coverage tool), D17 (slug rules), D18 (MCP library and layout), D19 (icon), D20 (Flutter version and codegen), D21 (store page shape), D22 (Flutter coverage rule), D23 (links before join), D24 (exit on tailnet failure), D25 (terminal QR), D29 (e2e build), D34 (Link widget), D39 (login link in API and page), D40 (e2e fake login).
- BRAINSTORM rows that are scope, which move to the first plan: "First platform and assistant" (D1), "When the first build is done" (D9), "First build", "The Tailscale login link" (D39).
- Family plan: D2 (not decided: the plan's open question), D3 (what must be in place first: sequencing), D6 (where the store runs: restates 0015 for that plan's scope).
