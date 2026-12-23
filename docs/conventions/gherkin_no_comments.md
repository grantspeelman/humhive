---
paths: ["features/**/*.feature", "quality/**/*.feature"]
contents: ['(?m)^\s*#']
---

# Write no comments in feature files

Leave every `#` comment out of a `.feature` file. If a scenario needs a comment to make sense, say it in the scenario's title or steps instead; put where a decision came from in the plan or discovery doc.

**Why:** the Gherkin is the specification and has to stand on its own. A comment that explains a scenario means the title or steps are unclear, and fixing them helps every reader. A comment that restates the scenario is noise that drifts out of date, since nothing runs it. Provenance (who decided, and their words) already has a home with the decision, in the plan or discovery doc.

## Verify

- `grep -rnE '^[[:space:]]*#' features/ quality/ --include=*.feature` finds nothing.
