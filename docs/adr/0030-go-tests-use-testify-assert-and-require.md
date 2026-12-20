# 30. Go tests use testify's assert and require

Date: 20 Dec 2026

## Status

Accepted

## Context

The Go unit tests used only the standard `testing` package. Every check was written by hand as `if got != want { t.Errorf(...) }`, so a test's checks took three lines each and its intent was hard to read. The owner finds Go tests hard to read and asked for something closer to RSpec for Ruby.

Every test file follows the same style, so the choice shapes how all Go tests are written and is costly to undo once they are converted.

## Decision

Go tests use [testify](https://github.com/stretchr/testify)'s `assert` and `require` packages (MIT licence). Tests stay plain `func TestX(t *testing.T)` functions, with table-driven tests and `t.Run` where they fit, so `go test`, coverage and gobco work as before. How to write them is in [the Go tests convention](../conventions/go_tests.md). godog stays the runner for the business scenarios in `features/`.

**Chosen over:** the standard library only (no dependency, but every check is a hand-written `if` and message); Ginkgo with Gomega (closest to RSpec, with `Describe` and `It`, but a whole framework with its own runner and a suite bootstrap in every package); GoConvey (less actively maintained).

## Consequences

Each check reads as one line, such as `assert.Equal(t, want, got)` or `require.NoError(t, err)`, and failures print a diff of the two values without a hand-written message.

Tests take a test-only dependency. testify isn't linked into the store binary.

All existing Go tests were converted to testify with its adoption, so there is one style. godog step functions in `features/` still return errors, because godog needs that.

## Source

The owner's request in a Claude Code session on 20 Dec 2026, choosing testify and converting every existing Go test.
