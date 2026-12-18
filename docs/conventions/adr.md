---
paths: ["docs/adr/**"]
---

# Record architecture decisions as ADRs from the template

Before writing an ADR, check the decision against [the guidelines in the index](../adr/README.md#when-to-write-one): what to log, what not to log, and the 6-month test. A decision that fails them keeps its D-number in its plan, or goes in a doc, a code comment or a convention.

Start a new ADR from [`docs/adr/template.md`](../adr/template.md): the Nygard sections (Status, Context, Decision, Consequences), a "Chosen over" line after the Decision, and a Source. Give it the next free number in [the index](../adr/README.md), name the file `NNNN-kebab-title.md`, and add it to the index's list in the same change.

**Why:** one layout lets a reader find the decision, what it beat and where it came from in any ADR, and the index stays the one list of them all.

- Keep the original decision date, not the date the ADR was written.
- Don't edit an accepted ADR. To change the decision, write a new ADR that supersedes it, and mark the old one "Superseded by NNNN" with a link. Repairing a link whose target moved, or turning a plain-text section name or step number into a link to its new home, is not an edit. Until slice S5 of [the split plan](../../plans/split-brainstorm-into-docs.md) merges, its S3 and S4 may still add a D-decision that folds into an ADR S2 wrote.
- Name a source in BRAINSTORM.md in plain text, not as a link, since that file is going away. A plan source may be linked.
- Link the evidence (for example a section of `docs/spike-findings.md`) instead of copying it.
- Move text from its source with as little rewording as possible.

## Verify

- The decision passes the "what to log" and "what not to log" checks in `docs/adr/README.md`; the 6-month test settles a borderline case.
- The ADR has Date, Status, Context, Decision, a "Chosen over" line, Consequences and Source.
- Its number and title are in `docs/adr/README.md`, linked to the file.
- No accepted ADR changed beyond a link repair, a new link to a moved section, or a Superseded status.
- `rake docs:links` passes.
