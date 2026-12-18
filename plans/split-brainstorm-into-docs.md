# Split BRAINSTORM.md into standard project docs

**Status:** Agreed · **Last revised:** 17 Dec 2026

## Outcome

`BRAINSTORM.md` is gone, and its content lives in standard-shaped docs that a new contributor or agent would expect to find: a vision, an architecture doc, a threat model, architecture decision records (ADRs), a roadmap and conventions.

**Real problem:** the project has moved past brainstorming (a skeleton runs), but its vision, design, threat model, decisions and to-do list still sit in one brainstorm file of 482 lines. Its own byline still calls it "Brainstorm notes".

**Done when:** `BRAINSTORM.md` no longer exists, `rake docs:links` (added by S1) passes, and architecture decisions are cited by ADR number in the plans and the code (S4's grep finds no replaced D-number outside `plans/`).

## Repo context

As of 17 Dec 2026.

- **Stack and layout:** one Go module at the root (`cmd/humhive`, packages under `internal/`), the Flutter store page in `frontend/`, godog scenarios in `features/`, Playwright tests in `e2e/`. Project scripts are Rake tasks (`Rakefile`, `rakelib/*.rake`), with their classes in `rakelib/lib/humhive/` and minitest specs in `rakelib/test/`. Toolchain pinned in `mise.toml` (Ruby 4.0.10, agent-apropos 0.5.0).
- **Docs today:**
  - `BRAINSTORM.md` (482 lines) at the root holds the vision, design, threat model, code design, decisions table and to-do list.
  - `docs/` has `conventions/` (`README.md`, `mcp_output.md` and an empty tracked `workflows/` holding a `.gitkeep`) and [`spike-findings.md`](../docs/spike-findings.md) (about 320 lines: what the packaging and tsnet spikes found, and the rules they set for the implementation). PR #39 replaced `docs/spikes/` and `spikes/` with it; its "Full record" section links the removed code and write-ups at commit `bd56134`. There is no `docs/README.md`, no `docs/adr/` and no `ROADMAP.md`.
  - `.sandbox/README.md` is the sandbox's own guide. Since PR #39 it no longer cites BRAINSTORM or its steps.
  - `plans/` has [the first workflow plan](first-workflow-skeleton.md) (Done, D1–D40, every slice ticked) and [the family security plan](family-security-layers.md) (Agreed, D1–D11, no slice ticked).
  - There are 13 tracked Markdown files.
- **Commands:**
  - Links: `rake docs:links` (S1), run in CI by the `docs` job (`.github/workflows/docs.yml`). It installs remark into `tools/remark/node_modules`, which git ignores. A `grep -r` over the tree finds matches in there, so this plan's greps use `git grep`, which reads tracked files only.
  - Tooling specs: `rake test`. Tasks: `rake -T`.
  - Go: `go test ./...`, `rake go:cover`. Flutter: `flutter test` in `frontend/`, `rake flutter:cover`.
  - The pre-commit hook (`lefthook.yml`) runs, on staged files, `gofmt -w`, `dart format`, `go vet`, `rake go:test_staged` and `flutter test`.
  - Conventions: `agent-apropos generate --check` and `agent-apropos lint --strict` (`.github/workflows/conventions.yml`). The lint fails if a convention's `paths` glob matches no tracked file.
  - CI: `.github/workflows/ci.yml`, whose `ci` job is the single required check. It calls the other workflows. The `conventions`, `secret-scan`, `duplication` and `docs` (the link check) jobs run on every change; `tooling`, `go`, `flutter`, `e2e` and `sbx` run only when their paths change. A new job must be added to the `ci` job's `needs` list and its gate rule, or it doesn't gate merging.
- **Relevant areas today:**
  - **Mentions of BRAINSTORM outside the file itself** (26 lines in 5 files, this plan aside; `git grep -n BRAINSTORM`): `AGENTS.md` (2: the intro, and the "Testing levels" pointer in the godog rule), `README.md` (1, under "Read more"), `plans/first-workflow-skeleton.md` (13), `plans/family-security-layers.md` (4) and `docs/spike-findings.md` (6). All six in the spike findings are links to `#decisions-and-next-steps` (lines 3, 35, 85, 123, 205, 264, for example the "CDN allowlist decision" and the "Backup and restore row"); lines 85 and 123 also link `#security-model` (the "threat table"), and line 205 also links the whole file ("aren't spelled out in BRAINSTORM.md").
  - **References that aren't links.** Many of those mentions name a section ("Security model", "Code design", "the decisions in BRAINSTORM.md") without linking to it. BRAINSTORM's "step N" numbers (the seven steps of "The original target: drop an HTML file") are cited the same way in BRAINSTORM itself (line 99 in the threat table, which S7 moves; lines 262 and 311–314 in the target and the hard parts, which S8 moves (line 262's step numbers refer to the target section itself and stay plain text); lines 432 and 438 in the decisions table, which S3 moves; lines 461, 466 and 473 in the checklists, which S9 moves) and, outside it, only in the first plan's "Later slices" (line 283, "step 6: per-app names"). The other matches of `git grep -n 'step [0-9]'` are steps of something else: `.sandbox/README.md`'s own setup steps, the README's own six-step list (line 190), the first plan's D37 row (the MCP server instructions' steps) and BRAINSTORM line 27 (the steps of its own "How it works end to end").
  - **D-number citations outside the plans:** 33 code and CI files cite the first plan's D-numbers in comments: 3 workflows (`go.yml`, `flutter.yml`, `e2e.yml`), 17 files under `internal/`, `cmd/humhive/release_test.go`, 5 under `frontend/` (its `README.md` included), 2 under `e2e/`, and 5 classes under `rakelib/lib/humhive/`. One doc cites them too: `docs/conventions/mcp_output.md` (D38). The spike findings cite none. The numbers cited in code and CI are D3, D4, D7, D12, D13, D15, D19, D23, D24, D26–D32, D34 and D37–D40. Get the list with `git grep -lw 'D[0-9]\{1,2\}'` (39 files): the 33, `mcp_output.md`, `BRAINSTORM.md`, the three plans, and `go.sum`, a false match. BRAINSTORM's "CDN allowlist" row (line 433) names the D3 charting library, a false match for D3 that moves with that row to its ADR.
  - **D-number citations in BRAINSTORM's body**, outside its decisions table: line 32 (D37, D38, in "How it works end to end"), line 123 (D36, in "Supply chain"), line 141 (D35, D39, in "Setup and onboarding"), line 184 (D15, D19, in "When the store runs on a laptop") and line 355 (D16, in "Libraries"). They move with their sections.
  - **BRAINSTORM's own decisions table** has 29 rows: 14 for the design the store is heading for, then 15 for the first build, most of which repeat D1–D15 of the first plan and cite them.
  - **The family plan** numbers its decisions D1–D11, which collide with the first plan's. Its S8 says to update BRAINSTORM's Security model, "Family and friends", UX principles, threat table and two decisions-table rows, says BRAINSTORM's security-layers checklist item links to that plan, and lists `BRAINSTORM.md` in its Areas. Its Done-when and S6 also point at BRAINSTORM.

## Requirements and constraints

- Text is moved with as little rewording as possible, so each PR can be reviewed as a move.
- No content is lost. Anything without a home in the table below gets one, named in the PR.
- References by section name or step number that aren't links (see Repo context) are turned into links to the new home when their section moves. `rake docs:links` can't catch these, so each PR greps for the moved section's name. If the new home doesn't exist yet when a reference moves (slices S3, S6, S7 and S8 can merge in any order), the slice that creates the home links the reference wherever it then sits: in BRAINSTORM, a new doc or an ADR.
- ADRs keep their original decision dates.
- An accepted ADR is not edited later, only superseded by a new one. This holds from the day S5 merges; until then, S3 and S4 may add to an ADR that S2 wrote when a D-decision folds into it. Repairing a link in an accepted ADR (because its target moved) is not an edit, nor is turning a plain-text section name or step number into a link to its new home, nor is marking it Superseded with a link to the new ADR.
- The finished first plan's ticked slices and history are not rewritten beyond swapping citations. Text moved into it (see the table below) is added as new sections, not worked into the old ones.
- AGENTS.md rules apply: sub-agents make the changes, and a different sub-agent reviews each one.
- No business behaviour changes, so there are no new godog scenarios. The link checker gets minitest specs.
- The link check covers tracked Markdown files only, so untracked files under `docs/` are left alone.

## Decisions

| # | Decision | Chosen | Over | Who |
|---|---|---|---|---|
| D1 | Main aim | Standard project docs: the content sits in files a newcomer would expect | Preserving decisions, smaller files, or separating today from the target as the lead aim | User |
| D2 | Template fit | Standard file names and main headings, with the existing text moved under them; gaps are left as short "not written yet" notes | Move only and reshape later; filling full templates (for example all twelve arc42 sections) | User |
| D3 | ADRs and D-numbers | ADRs replace the plans' D-numbers | Keeping both with cross-links; converting the BRAINSTORM table only | User |
| D4 | How far the replacement goes | Only decisions that are architecture become ADRs, and plans and code comments cite the ADR for those. Implementation-detail decisions keep their D-number in their plan. The family plan's kept D-numbers collide with the first plan's, so code that cites one names the plan (or cites the slice) | Every D becomes an ADR (about 60 ADRs); plans only, leaving code comments | User |
| D5 | ADR format | Nygard (Context, Decision, Consequences, Status) plus a "Chosen over" line carried from the plan tables. Evidence stays in the spike results, linked | MADR; plain Nygard | User |
| D6 | To-do list | `ROADMAP.md` at the root, in Now / Next / Later shape, linking to a plan where one covers the item | GitHub Issues; the plans' "Later slices" only | User |
| D7 | Vision | `docs/vision.md`; the README keeps its short pitch and links to it | Folding it into the README; into the architecture doc's introduction | User |
| D8 | Link check | A Rake task wrapping remark-validate-links (with remark-cli, pinned in `tools/remark/`), with specs, run in CI | A hand-written link parser in the Rake task (built first in S1, then replaced); checking by hand; lychee | User |
| D9 | The old file | Delete `BRAINSTORM.md`; `docs/README.md` becomes the index | A signpost stub; an archived copy | User |
| D10 | Ordering | This plan runs before the family security plan starts, and revises it | Side by side; the family plan first | User |
| D11 | What the link check covers | Links to any file, code files included, since code paths rot too and checking that a file exists costs nothing. Its limits: line anchors (`#L12`) aren't supported (with `repository: false`, which stops links to GitHub permalinks at old commits being read as local paths, remark-validate-links takes them for headings and reports them missing, so docs don't use them; none did); root-relative links (`/x.md`) aren't checked; an untracked file counts as a valid target; raw HTML isn't read, so a link in `<a href>` isn't checked and a link to an `<a name>` or `id` anchor is reported missing | Markdown-to-Markdown links only; checking line anchors against the file's line count (what the hand-written checker did) | Implementer, in S1 |

These are decisions about the docs, not the product's architecture, so they stay as this plan's D-numbers and don't become ADRs.

## Assumptions and risks

- **[A1]** A decision gets an ADR if it passes the ADR guidelines in [`docs/adr/README.md`](../docs/adr/README.md#when-to-write-one) (what to log, what not to log, the 6-month test), adopted in S2's review. The implementer proposes the whole list in S2, covering BRAINSTORM's table and both plans, and the user checks it in S2's review. S3–S5 only fill it in. (Affects S2–S5.)
- **[A2]** ADRs live in `docs/adr/NNNN-kebab-title.md`, numbered from 0001 in decision-date order, each keeping its original date, with an index in `docs/adr/README.md`. The numbers are set by S2's list. An ADR found to be needed after S2 takes the next free number, whatever its date. A date comes from the row's own text ("decided 9 Dec 2026"), else the plan's change log, else the commit that first added the row. (Affects S2–S5.)
- **[A3]** "For now" decisions (for example "How apps are reached, for now") become ADRs too; the later decision supersedes them. The new ADR names the one it will supersede, and the old one is marked Superseded only when the slice that builds the change merges. (Affects S3–S5.)
- **[A4]** `docs/architecture.md` keeps the existing "the skeleton doesn't do this yet" notes, under Today and Target parts, without a rewrite. (Affects S8.)
- **[A5]** The threat model uses headings in the STRIDE / OWASP layout (assets, trust boundaries, threats and mitigations, accepted risks). Tagging each threat with a STRIDE category is new content and is left as a "not written yet" note. (Affects S7.)
- **Risk:** content is lost in a move. → Each slice's PR lists the BRAINSTORM sections it emptied and where each went.
- **Risk:** a reference by section name or step number ("BRAINSTORM's Security model", "the step 6 spike") is left pointing at nothing, and the link check can't see it. → Each PR greps for the moved section's name and turns what it finds into links, and step numbers follow the same rule under Requirements: the slice that moves a "step N" links it if the target section exists (S8 has merged), otherwise S8 links it wherever it then sits.
- **Risk:** the anchor check disagrees with GitHub about a heading's anchor, and passes a broken link or fails a good one. → S1's check uses remark-validate-links, which makes anchors with github-slugger, GitHub's own rules (punctuation dropped, backticks, duplicate headings getting `-1`, `-2`); those cases were tried by hand, for example `#later-slices-agreed-out-of-scope-for-this-plan`.
- **Risk:** anchors linked from outside the repo break. → Accepted (D9).
- **Risk:** code comment churn in S4. → Comments only; the Go and Flutter tests, `gofmt -l .` and the PR's `go`, `flutter` and `e2e` CI jobs confirm nothing else changed.
- **Risk:** the family plan starts early and edits BRAINSTORM or cites its own D-numbers in code. → D10: S5 revises it before it starts.
- **Risk:** the link check never runs on a docs-only change, because the `tooling` job only runs when the Rake files change. → S1 runs it on every change, as the `conventions` job does, and adds it to the `ci` gate.

## Where each part goes

Every `##` and `###` section of `BRAINSTORM.md` (line numbers as of 17 Dec 2026) has a home.

| New home | BRAINSTORM sections | Standard |
|---|---|---|
| `docs/vision.md` | Overview (5: the pitch, who it's for, design goal, guiding principle); Prior art and building blocks (198, with its "Related write-up" link) | One-page product vision |
| `docs/architecture.md` | What runs today (17); How it works end to end (25); Architecture (39, with the ASCII diagram); Deploy paths (73); Making the network parts simple (150) and its subsections: Setting up the host (154), Adding a phone or laptop (161), Family and friends (170), When the store runs on a laptop (180), Opening apps from the phone (190), and the Sources line; The original target: drop an HTML file (260), under Target, keeping its step numbers; The hard parts, and how to prove them (309), under a "Risks" heading, keeping its links to `docs/spike-findings.md`; What differs on Windows (328) | arc42 headings (a chosen few, its risks section included) and a C4-style context and container diagram (the existing ASCII diagram) |
| `docs/threat-model.md` | Security model (89, with the threat table); Supply chain (108) | STRIDE / OWASP threat-model layout |
| `docs/ux.md` | UX principles (125); Setup and onboarding (137) | Design-principles doc |
| `docs/code-design.md` | Code design (335, its opening paragraph); Shape (339); Libraries (347); Hexagonal layout (358); Testing levels (371); Risks to prove first (418) | arc42 building blocks and cross-cutting concepts |
| `docs/conventions/cucumber_style.md` | Cucumber style (390) | agent-apropos convention scoped to `features/**` |
| `docs/adr/` | Decisions and next steps (423): the decisions-table rows that are architecture; the architecture D-decisions of both plans | Nygard ADRs |
| `ROADMAP.md` | Decisions and next steps (423): the checklists, ticked items included (as a short Done list), and the "Leaning towards" note | Now / Next / Later |
| `plans/first-workflow-skeleton.md` | First workflow: ask the assistant, open the app on a phone (216: the done skeleton), as a new section, where the plan doesn't already say it; the last paragraph of What the iPhone showed (the skeleton's own iPhone checks), the same way; the scope-only decisions-table rows (for example "When the first build is done", "First build") | Existing repo convention |
| `docs/spike-findings.md` (existing) | What the iPhone showed (316): its intro and five findings, dropped as duplicates of what's there; any missing fact added | Existing repo doc |

"What the iPhone showed" summarises the iPhone half of the packaging spike. `docs/spike-findings.md` already says the same, in more detail: the iPhone setup under "Packaging spike", and the iPhone parts of Q2, Q3, Q4, "Backup save" and "Storage on iPhone". So its intro and five bullets are dropped as duplicates; a fact found missing from the spike findings is added to the matching section there. Its last paragraph, on the skeleton's own iPhone checks, belongs with the skeleton, so it goes to the first plan with "First workflow"; the plan's S4, S5 and S6b results already say most of it.

"The original target", "The hard parts" and "What differs on Windows" sit under "First workflow" in BRAINSTORM but go to the architecture doc, not the plan: the original target is still the target for drag and drop, and its step numbers are cited widely. References to "step N" are repointed to that section of the architecture doc.

Not moved: the file's title "Humhive — how it works" and its byline (line 3: "Brainstorm notes · 3 Dec 2026, revised 16 Dec 2026 · …"), and the paragraph that introduces the decisions table. They describe the file itself; git history keeps them.

## Slices

- [x] **S1: The link check** (the tool every later slice is checked with)
  - Aim: `rake docs:links` fails, naming the file, line and target, on a broken relative link or a broken heading anchor between tracked Markdown files. Anchors follow GitHub's heading-slug rules. CI runs it on every change, docs-only ones too.
  - Areas: `rakelib/docs.rake`, a class under `rakelib/lib/humhive/`, its spec under `rakelib/test/humhive/`, remark's pins and settings in `tools/remark/`, a CI job or step called from `.github/workflows/ci.yml` (and listed in the `ci` job's `needs` and gate rule), any Markdown file with a link that is already broken.
  - Done check: `rake test` passes (specs for the task's wrapper around remark); `rake docs:links` fails on a broken link and a broken anchor, and passes links to headings with punctuation, backticks and duplicates (these rest on remark-validate-links and its github-slugger, and were tried by hand); `rake docs:links` passes on the repo as it is (fixing any link already broken); the CI run of the PR shows the check ran and `ci` passed; the first docs-only PR (one of S6–S8) shows the link-check job ran.
  - Depends on: none
- [x] **S2: The ADR home and the first three ADRs** (proves the format)
  - Aim: `docs/adr/` exists with an index (`README.md`: the list, the statuses, how to supersede), a template in the D5 format, and a convention `docs/conventions/adr.md` scoped to `docs/adr/**`. AGENTS.md gains a line saying architecture decisions are recorded as ADRs. The index holds the whole proposed ADR list (number, title, date, source row or D-number; a source in BRAINSTORM is named in plain text, not linked, since the file goes in S9), covering BRAINSTORM's table, the first plan and the family plan, for the user to check (A1, A2). Three of them are written: one from BRAINSTORM's table with spike evidence (for example "App frame setup"), one "for now" decision, and one that a code comment cites by D-number; that comment and that plan row now cite the ADR. Their BRAINSTORM table rows are replaced by links. Before hand-writing the template or the index, the implementer checks the well-known ADR tools and templates (Nygard's template as adr-tools ships it, adr-tools' generated index, MADR's tooling, log4brains) and suggests the one that fits D5 in the PR; a tool is added only if the user agrees and it earns its place (D5's format holds either way).
  - Areas: `docs/adr/`, `docs/conventions/adr.md`, `AGENTS.md`, `BRAINSTORM.md` (three rows), `plans/first-workflow-skeleton.md` (one row), the code file whose comment changes, and a pinned tool's config if one is agreed.
  - Done check: `rake docs:links` passes; `agent-apropos generate --check` and `agent-apropos lint --strict` pass; `go test ./...` passes if a Go comment changed; the PR names the ADR tools and templates checked and which, if any, was used; the user has agreed the list in review.
  - Depends on: S1 · rests on [A1], [A2]
- [ ] **S3: The rest of the decisions table**
  - Aim: the remaining architecture rows of BRAINSTORM's table become the ADRs S2's list gives them. Scope-only rows (for example "When the first build is done", "First build") move to the first plan. The table and its opening paragraph are removed from BRAINSTORM and replaced by a link to the ADR index. Mentions of "the decisions in BRAINSTORM.md" elsewhere link to the ADR or the index, including the six `#decisions-and-next-steps` links in `docs/spike-findings.md` (each to the ADR for the row it names, or the index). The "step 6" in the "App addresses" and "App frame setup" rows (lines 432 and 438) links to the architecture doc's target section if S8 has merged; otherwise S8 links it in the ADR, by the rule under Requirements.
  - Areas: `docs/adr/`, `BRAINSTORM.md`, `plans/first-workflow-skeleton.md`, `docs/spike-findings.md` (lines 3, 35, 85, 123, 205 and 264).
  - Done check: `rake docs:links` passes; `grep -c '^| Question | Decision |' BRAINSTORM.md` prints 0; `git grep -n 'BRAINSTORM.md#decisions-and-next-steps' -- ':!plans/split-brainstorm-into-docs.md'` finds nothing; the PR lists every one of the 29 former rows with its new home.
  - Depends on: S2 · rests on [A1], [A3]
- [ ] **S4: The first plan's D-numbers**
  - Aim: the architecture decisions among D1–D40 become the ADRs S2's list gives them, or fold into the ADR from S2 or S3 that already covers them (most of D1–D15 repeat table rows). The plan's table row for each links to the ADR. Code and CI comments, and the docs, that cite those D-numbers cite the ADR instead. The others keep their D-number.
  - Areas: `docs/adr/`, `plans/first-workflow-skeleton.md` (table rows and citations only), the 33 code and CI files listed under Repo context, `docs/conventions/mcp_output.md`, `BRAINSTORM.md`, or the new docs its sections have moved to (the body citations listed under Repo context).
  - Done check: `rake docs:links` passes; `go test ./...` and `rake test` pass; `flutter test` in `frontend/` passes; `gofmt -l .` prints nothing; the PR's `go`, `flutter` and `e2e` CI jobs pass; for each replaced D-number, a grep such as `git grep -nw 'D3' -- ':!plans/' ':!go.sum' ':!docs/adr/'` finds none (`docs/adr/` is left out because its index and ADRs name their source D-numbers by design, and it holds the D3 charting library wherever S3 put the "CDN allowlist" row: its ADR, per S2's list); the PR lists which D-numbers became which ADR and which stayed.
  - Depends on: S3 · rests on [A1]
- [ ] **S5: The family plan revised**
  - Aim: the family plan's architecture decisions among D1–D11 become the ADRs S2's list gives them, and the plan cites them. Each is Accepted and names the ADR it will supersede (for example the ADRs for "Who callers are" and "How apps are reached, for now"); the old ADR is marked Superseded only when the family slice that builds the change merges. D11 is a Proposed ADR listing its candidates. D2 ("Not decided") gets no ADR and stays that plan's open question. The plan's other decisions keep their D-numbers; because those collide with the first plan's, the plan says that code citing one names the plan or cites the slice. Its Done-when, S6 and S8 (Aim and Areas), which point at BRAINSTORM, now say which new doc to update and which ADR to supersede. Its S8 pointer to BRAINSTORM's security-layers checklist item names `ROADMAP.md` (a code-formatted path, since the file doesn't exist until S9). It gets a change-log entry. From this slice on, an accepted ADR is only superseded.
  - Areas: `docs/adr/`, `plans/family-security-layers.md`.
  - Done check: `rake docs:links` passes; `grep -n BRAINSTORM plans/family-security-layers.md` shows only change-log history.
  - Depends on: S4, S7, S8 (the family plan points at the threat model, "Family and friends" and UX principles, so their new homes must exist)
- [ ] **S6: Code design and Cucumber style**
  - Aim: `docs/code-design.md` holds the Code design section (Shape, Libraries, Hexagonal layout, Testing levels, Risks to prove first). `docs/conventions/cucumber_style.md` holds Cucumber style, with `paths` for `features/**`, so an agent gets it when writing a feature file. AGENTS.md's "Testing levels" pointer names the new doc. The first plan's D7 row, which points at BRAINSTORM's design, links to it. The sections are gone from BRAINSTORM.
  - Areas: `docs/code-design.md`, `docs/conventions/cucumber_style.md`, `AGENTS.md`, `BRAINSTORM.md`, `plans/first-workflow-skeleton.md` (the D7 row).
  - Done check: `rake docs:links` passes; `agent-apropos generate --check` and `agent-apropos lint --strict` pass; `grep -n '^## ' BRAINSTORM.md` no longer lists "Code design"; `git grep -n 'Code design\|Testing levels\|Cucumber style'` shows only links to the new docs, history, and this plan.
  - Depends on: S1
- [x] **S7: Threat model**
  - Aim: `docs/threat-model.md` holds the Security model (with its threat table) and Supply chain under the A5 headings, taken from a well-known threat-model template (for example OWASP's threat modeling cheat sheet) rather than made up. The README's "What keeps it safe" links to it. Pointers to BRAINSTORM's Security model or threat table that a reader would follow link here, including the two `#security-model` links in `docs/spike-findings.md`. The threat table's "step 6" (line 99) links to the architecture doc's target section if S8 has merged; otherwise S8 links it in the threat model, by the rule under Requirements. The sections are gone from BRAINSTORM.
  - Areas: `docs/threat-model.md`, `README.md`, `BRAINSTORM.md`, `docs/spike-findings.md` (lines 85 and 123).
  - Done check: `rake docs:links` passes; `grep -n '^## ' BRAINSTORM.md` no longer lists "Security model" or "Supply chain"; `git grep -n 'BRAINSTORM.md#security-model' -- ':!plans/split-brainstorm-into-docs.md'` finds nothing; `git grep -n 'Security model\|threat table'` shows only links to the new doc, history, this plan, and the family plan (S5); the PR names the threat-model template used.
  - Depends on: S1 · rests on [A5]
- [ ] **S8: Architecture, vision and UX**
  - Aim: `docs/architecture.md`, `docs/vision.md` and `docs/ux.md` hold the sections the table above gives them. The architecture doc keeps the "not yet" notes under Today and Target parts (A4), with "The original target: drop an HTML file" under Target and "The hard parts, and how to prove them" under a "Risks" heading that keeps its links to `docs/spike-findings.md` (its "on the iPhone (below)", which pointed at "What the iPhone showed", becomes a link to the spike findings' "Packaging spike" section, `docs/spike-findings.md#packaging-spike`, which covers the whole iPhone run). References to "step N" that a reader would follow link to the target section. The README keeps its short pitch and links to the vision (D7). The sections are gone from BRAINSTORM.
  - Areas: `docs/architecture.md`, `docs/vision.md`, `docs/ux.md`, `README.md`, `BRAINSTORM.md`, the files that cite "step N": `plans/first-workflow-skeleton.md`'s "Later slices" (the only one outside BRAINSTORM today, see Repo context), plus `docs/threat-model.md` (line 99's "step 6") if S7 merged first and the "App addresses" and "App frame setup" ADRs in `docs/adr/` (lines 432 and 438) if S3 merged first.
  - Done check: `rake docs:links` passes; `grep -n '^## ' BRAINSTORM.md` lists none of the moved sections (at most "First workflow" and "Decisions and next steps", plus whatever S3, S6 and S7 haven't yet removed); `grep -n '^### ' BRAINSTORM.md` lists only "What the iPhone showed" (plus S6's, if not yet removed); `git grep -n 'step [0-9]'` has been read through, and each match is a link (in `docs/threat-model.md` and `docs/adr/` too, where S7 or S3 moved a citation first), history, a step of something else (`.sandbox/README.md`'s setup steps, the README's own list, the first plan's D37 row), or the target section's own step numbers.
  - Depends on: S1 · rests on [A4]
- [ ] **S9: Roadmap and clean-up**
  - Aim: `ROADMAP.md` holds the checklists and the "Leaning towards" note in Now / Next / Later shape, linking to a plan where one covers the item; the family plan's `ROADMAP.md` pointer (S5) becomes a link. "First workflow" and the last paragraph of "What the iPhone showed" (the skeleton's own iPhone checks) go to the first plan as a new section, where the plan doesn't already say them. The rest of "What the iPhone showed" is dropped as a duplicate of `docs/spike-findings.md`, after any fact missing there is added to the matching section (the PR names each one, or says there were none). The checklists' step citations (lines 461, 466 and 473) link to the architecture doc's target section, which exists by then (S9 depends on S8). `docs/README.md` is the index of the docs, `docs/spike-findings.md` included. The README's "Read more" and AGENTS.md's intro point at the new docs. Any link to BRAINSTORM left in `docs/spike-findings.md` (line 205's link to the whole file, if S3 left it) points at the new doc that holds what it means. In the first plan, the same rule applies: pointers a reader would follow (the D15 row, A3 and "Later slices") are repointed; text that says what was true or done at the time stays (Repo context "as when the plan was agreed", the ticked S9 slice and the change log). `BRAINSTORM.md` is deleted.
  - Areas: `ROADMAP.md`, `docs/README.md`, `docs/spike-findings.md`, `README.md`, `AGENTS.md`, `plans/first-workflow-skeleton.md`, `plans/family-security-layers.md`, `BRAINSTORM.md`.
  - Done check: `test ! -e BRAINSTORM.md`; `rake docs:links` passes; `agent-apropos lint --strict` passes; `git grep -n BRAINSTORM` shows only plan change logs, the history in the first plan described above, this plan, and plain-text sources in `docs/adr/` (no links, and nothing else in `docs/`); `git grep -n 'step [0-9]'` has been read through as in S8.
  - Depends on: S3, S4, S5, S6, S7, S8

S6, S7 and S8 only need S1, so they can run alongside S2–S4.

## Open questions

| Question | Why it matters | Who can answer | Blocks |
|---|---|---|---|
| Exactly which D-decisions and table rows are architecture (A1)? | Sets how many ADRs there are, their numbers, and which code comments change | The user, in review of S2's proposed list | S3, S4, S5 (S2's three ADRs can merge with the list still open only if the user agrees their numbers) |

## Change log

- 17 Dec 2026: Plan agreed.
- 17 Dec 2026: review fixes (where "The original target", "The hard parts" and "What the iPhone showed" go; references that aren't links; S2 proposes the whole ADR list; superseding and the family plan's decisions; exact done checks; GitHub anchor rules).
- 17 Dec 2026: S1 done: the link check, `rake docs:links`, runs in CI on every change through the `docs` job. The first open question is answered (D11). The last part of S1's done check, that a docs-only PR shows the job ran, is to be seen in S6–S8.
- 17 Dec 2026: S1's hand-written link checker replaced by remark-validate-links, wrapped by `rake docs:links` (D8, D11). Line anchors are no longer checked.
- 17 Dec 2026: revised against current `main`. The plan was cut against a `main` that predated PR #39, which replaced `docs/spikes/` and `spikes/` with `docs/spike-findings.md`. Repo context, the "Where each part goes" table and S2–S9 now match: "What the iPhone showed" is dropped as a duplicate of the spike findings (its skeleton paragraph goes to the first plan) instead of going to a new `docs/spikes/README.md`; the spike findings' links to BRAINSTORM are repointed in S3, S7 and S9; the greps use `git grep`, since `rake docs:links` installs remark under `tools/remark/node_modules`; S2 and S7 check for a well-known ADR tool or template and threat-model template first, and their PRs name it. After review: BRAINSTORM's own "step N" citations are named, and the slice that moves one links it if S8 has merged, otherwise S8 links it wherever it then sits; likewise a moved section's name-references are linked wherever they then sit, ADRs included (turning one into a link isn't an ADR edit); S4's grep leaves out `docs/adr/`; ADRs name BRAINSTORM sources in plain text; S8 links the iPhone run to `#packaging-spike`. Slice order and dependencies are unchanged.
- 17 Dec 2026: S2 done: `docs/adr/` with its index, template and convention, the proposed list of 33 ADRs, and ADRs 0010, 0016 and 0027. Their BRAINSTORM rows, the first plan's D38 row and the comment in `internal/mcpserver/server.go` now point at them. No ADR tool added; adr-tools is suggested in the PR as optional.
- 17 Dec 2026: S7 done: `docs/threat-model.md` holds the Security model and Supply chain under the headings of OWASP's Threat Modeling Cheat Sheet (system modeling with assets and trust boundaries, threats and mitigations with the threat table and supply chain, accepted risks, review and validation); step 6 left as plain text for S8.
- 18 Dec 2026: S2 review: the ADR list cut to 28 against the user's ADR guidelines, recorded in `docs/adr/README.md`; A1 now points at them. ADR 0016 became 0015 and 0027 became 0023.
- 18 Dec 2026: S2 review: 0001 (One store per household, to the vision) and 0004 (CDN allowlist, to the roadmap) dropped; the list renumbered to 26, so the written ADRs are 0008, 0013 and 0021.
