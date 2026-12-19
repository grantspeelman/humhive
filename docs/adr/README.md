# Architecture decision records

An architecture decision record (ADR) holds one decision about Humhive's architecture: why it was needed, what was chosen and over what, and what follows from it. Each ADR uses the [template](template.md): the Nygard layout (Status, Context, Decision, Consequences) plus a "Chosen over" line and a Source.

## When to write one

A good rule of thumb is to write an ADR whenever a decision has a high cost of change or sparks meaningful debate among the team. Run every candidate through the checks below before writing it.

### What to log

- **System structure and topology:** choosing between a monolith and microservices, adopting an event-driven architecture, or adding a message broker. In Humhive: one binary with a local MCP server (0012).
- **Data storage and management:** picking a primary database (for example PostgreSQL or MongoDB), how data is partitioned, or adding a caching layer. In Humhive: SQLite through modernc.org/sqlite (0006), app data in browser storage (0003), offline caching (0011).
- **Core frameworks and libraries:** adopting a major dependency that dictates how code is written (for example React or Vue, or an ORM). In Humhive: the store page as a Flutter web build (0017).
- **Cross-cutting concerns:** authentication and authorisation mechanisms (OAuth2, JWTs), logging and observability pipelines, or error-handling standards. In Humhive: who callers are (0018, 0025), separate wrapper and frame origins (0008).
- **External integrations and APIs:** the API style (REST, GraphQL, gRPC), versioning, or lock-in to a third-party vendor (for example Stripe or Adyen). In Humhive: one GraphQL schema as the API contract (0005), Tailscale built in with tsnet (0001), MCP tools replying with text only (0021).
- **Infrastructure and deployment:** a cloud provider, container orchestration (for example Kubernetes or serverless), or how CI/CD deploys. In Humhive: no public deploy endpoint (0004), `humhive install` and its systemd user service (0015).
- **Non-functional trade-offs:** giving up strict consistency for high availability, or taking a slightly slower algorithm to use far less memory. In Humhive: accepting tailnet-wide cookies with mitigations (0010).
- **Reversals and deprecations:** why an earlier decision is being undone, or why a legacy system is retired. In Humhive: an ADR that supersedes a "for now" one, such as 0024 superseding 0013.

### What not to log

To prevent "ADR fatigue" and keep the repository clean, skip decisions that are easily reversible or already covered by other tools.

- **Routine implementation details:** naming conventions, folder structures or minor refactoring. Leave these to linters and code review.
- **Obvious or uncontested choices:** decisions where there was only one viable option and no trade-offs were weighed.
- **Temporary workarounds:** quick bug fixes or short-lived feature flags. Use code comments or the issue tracker. A "for now" decision gets an ADR when it sets the current structure or accepts a risk until a planned ADR replaces it (0012, 0013, 0018). One that only describes what isn't built yet doesn't (first plan D4).
- **Product requirements:** what the system should do from a user's point of view. These belong in the vision, the roadmap or a plan, not in an ADR.

### The 6-month test

If you are unsure, ask: "If a new engineer joins six months from now and asks 'Why did we build it this way?', will the answer require explaining trade-offs that aren't obvious from reading the code?" If yes, write an ADR.

### Where other decisions go

A decision that fails these checks stays where it was made: a D-number in its plan, the architecture or vision docs, a code comment, or a convention in `docs/conventions/` (or a linter rule, if a tool can enforce it).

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

Files are named `NNNN-kebab-title.md`. The first list below is numbered in the order the decisions were made, and each ADR keeps its original decision date. Within one day, BRAINSTORM decisions-table rows come first, in table order, then other BRAINSTORM sections (the "Libraries" section, for 0005 and 0006), then plan D-numbers (the first plan, then the family plan). An ADR added later takes the next free number, whatever its date. Add every new ADR to the list.

## The list

ADRs not yet written have no link. Their text is still in their source until it moves.

| # | Title | Date | Status | Source |
| --- | --- | --- | --- | --- |
| [0001](0001-tailscale-built-into-the-store-with-tsnet.md) | Tailscale built into the store with tsnet | 3 Dec 2026 | Accepted | BRAINSTORM row "Tailscale on the host" |
| [0002](0002-each-app-has-its-own-https-names.md) | Each app has its own HTTPS names | 3 Dec 2026 | Accepted | BRAINSTORM row "App addresses" (how: 0026) |
| [0003](0003-app-data-stays-in-browser-storage.md) | App data stays in browser storage | 3 Dec 2026 | Accepted | BRAINSTORM row "App data". Backup through the wrapper (rows "App data" as revised, "Backup and restore": the app hands a JSON backup to the wrapper, which saves it; restore is in the app) was decided 9 Dec 2026 and folds in; the backup limits and file naming go to the architecture doc |
| [0004](0004-no-public-deploy-endpoint.md) | No public deploy endpoint | 3 Dec 2026 | Accepted | BRAINSTORM row "Deploy paths" |
| [0005](0005-one-graphql-schema-is-the-api-contract.md) | One GraphQL schema is the API contract (gqlgen, typed Flutter client) | 3 Dec 2026 | Accepted | BRAINSTORM "Libraries" section (GraphQL server and typed client rows); first plan D7 (its GraphQL part) |
| [0006](0006-sqlite-through-modernc-sqlite.md) | SQLite through modernc.org/sqlite | 3 Dec 2026 | Accepted | BRAINSTORM "Libraries" section (Database row) |
| [0007](0007-flag-the-leaks-the-csp-and-sandbox-cant-block.md) | Flag the leaks the CSP and sandbox can't block | 9 Dec 2026 | Accepted | BRAINSTORM row "Leaks the CSP and sandbox cannot block" |
| [0008](0008-separate-wrapper-and-frame-origins.md) | Separate wrapper and frame origins per app (setup b) | 9 Dec 2026 | Accepted | BRAINSTORM rows "App frame setup" + "App frame sandbox tokens" |
| [0009](0009-hash-based-script-src-for-inline-scripts.md) | Hash-based script-src for inline scripts | 9 Dec 2026 | Accepted | BRAINSTORM row "Inline scripts in apps" |
| [0010](0010-accept-tailnet-wide-cookies-with-mitigations.md) | Accept tailnet-wide cookies, with mitigations | 9 Dec 2026 | Accepted | BRAINSTORM row "Cookies" |
| [0011](0011-offline-cache-first-then-refresh.md) | Offline: cache first, then refresh | 9 Dec 2026 | Accepted | BRAINSTORM row "Offline caching" |
| [0012](0012-one-binary-store-and-local-mcp-server-for-now.md) | One binary: the store and a local MCP server, on the Claude Code machine, for now | 13 Dec 2026 | Accepted (for now) | First plan D2 + D11; BRAINSTORM rows "Where the store runs", "How the assistant deploys" (its D11 part) |
| [0013](0013-one-tsnet-node-and-one-origin-for-now.md) | Apps are reached through one tsnet node and one origin, for now | 13 Dec 2026 | Accepted (for now: 0024 will supersede it, 0026 says how) | First plan D3 + D13; BRAINSTORM row "How apps are reached, for now" |
| [0014](0014-claude-learns-the-rules-from-the-mcp-server-and-one-skill.md) | Claude learns the rules from the MCP server and one skill | 13 Dec 2026 | Accepted | First plan D5 + D36; BRAINSTORM rows "How the assistant deploys" (its D5 part), "The skill" |
| [0015](0015-humhive-install-sets-up-a-systemd-user-service.md) | `humhive install` sets up a systemd user service | 13 Dec 2026 | Accepted | First plan D6 + D35; BRAINSTORM row "Install" (its D6 and D35 parts) |
| [0016](0016-ports-and-adapters-with-fakes-and-the-testing-bar.md) | Ports and adapters with fakes, and the testing bar | 13 Dec 2026 | Accepted | First plan D7 (D14 stays; the GraphQL part is in 0005); BRAINSTORM row "Code bar" |
| [0017](0017-the-store-page-is-a-flutter-web-build.md) | The store page is a Flutter web build embedded in the store | 13 Dec 2026 | Accepted | First plan D8 + D27; BRAINSTORM rows "Frontend", "Install" (its D27 part) |
| [0018](0018-localhost-and-tailnet-callers-are-the-owner-for-now.md) | `localhost` and tailnet callers are the owner, for now | 13 Dec 2026 | Accepted (for now: 0025 will supersede it) | First plan D10; BRAINSTORM row "Who callers are" |
| [0019](0019-the-store-sends-no-logs-to-tailscale.md) | The store sends no logs to Tailscale | 13 Dec 2026 | Accepted | First plan D26 |
| [0020](0020-the-store-page-loads-code-and-fonts-only-from-the-store.md) | The store page loads code and fonts only from the store | 15 Dec 2026 | Accepted | First plan D28 |
| [0021](0021-mcp-tools-reply-with-text-only.md) | MCP tools reply with text only | 16 Dec 2026 | Accepted | First plan D38 + D37; BRAINSTORM row "MCP replies" |
| [0022](0022-family-join-the-owners-tailnet.md) | Family join the owner's tailnet | 16 Dec 2026 | Accepted | Family plan D4 |
| [0023](0023-the-person-who-deploys-an-app-owns-it-just-me-by-default.md) | The person who deploys an app owns it; Just me by default | 16 Dec 2026 | Accepted | Family plan D5 + D10 |
| [0024](0024-each-app-is-served-on-its-future-frame-name.md) | Each app is served on its future frame name | 16 Dec 2026 | Accepted (will supersede 0013) | Family plan D7 |
| [0025](0025-callers-are-identified-by-listener-and-whois-and-the-store-enforces-sharing.md) | Callers are identified by listener and WhoIs, and the store enforces sharing | 16 Dec 2026 | Accepted (will supersede 0018) | Family plan D8 + D9 |
| [0026](0026-how-per-app-names-work.md) | How per-app names work | 16 Dec 2026 | Proposed | Family plan D11 |

Notes:

- 0004: Undoing it needs sign-in for callers off the tailnet and reopens the risks 0007, 0010 and 0013 accept.
- 0026: Two stores on one tailnet would ask for the same names, so the code must use the name Tailscale gives, as the store's own name does today.

"First plan" is [the first workflow plan](../../plans/first-workflow-skeleton.md) and "family plan" is [the family security plan](../../plans/family-security-layers.md). A "+" joins sources that fold into one ADR. BRAINSTORM rows are rows of the decisions table in BRAINSTORM.md. BRAINSTORM sources are named in plain text because that file is going away.

### Folded in after review

These rows were separate ADRs on the first proposed list. They now fold into another ADR:

- BRAINSTORM row "Backup and restore": its architectural point folds into 0003. Its limits (5 MiB, 5 seconds, the file name) are implementation detail and go to the [architecture doc](../architecture.md#backup-and-restore).
- BRAINSTORM row "App frame sandbox tokens": easy to revisit, so it folds into 0008.

### Dropped after review

These were on the first proposed list but fail the "what not to log" checks or aren't decided yet:

- BRAINSTORM row "Who owns a store" (One store per household): product scope, and nothing in the code stops two stores on one tailnet. It goes to the [vision](../vision.md#overview).
- BRAINSTORM row "CDN allowlist" (Allow only measured CDN libraries): a to-do until the allowlist is measured and built. It goes to the roadmap, and its ADR is written when the allowlist is built.
- BRAINSTORM row "v1 scope": a product requirement. It goes to the [vision](../vision.md#overview).
- First plan D4 ("What the store does to an app, for now"): it only describes what the first slice doesn't build yet, and sets no structure or risk of its own. 0008, 0009 and 0011 record the target. It stays D4 (and D15 stays).
- First plan D12 (with D31 and D33, "App identity"): a naming rule, clear from the code. It stays D12.
- First plan D30 (with D32): easy to reverse, and nothing is built on it yet. It stays.
- Family plan D1: a product requirement. It stays.

### Not architecture

These keep their D-number, or move as scope:

- First plan: D1, D4, D9, D12, D14, D15, D16, D17, D18, D19, D20, D21, D22, D23, D24, D25, D29, D30, D31, D32, D33, D34, D39, D40.
- BRAINSTORM rows that move to the first plan: "First platform and assistant", "When the first build is done", "First build", "The Tailscale login link", "What the store does to an app, for now", "App identity".
- BRAINSTORM row that moves to the [vision](../vision.md#overview): "v1 scope".
- Family plan: D1, D2 (its open question), D3, D6.
