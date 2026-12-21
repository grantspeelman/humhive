---
paths: ["**/*_test.go"]
---

# Write Go test checks with testify's assert and require

Go tests use [testify](https://github.com/stretchr/testify) ([ADR 0033](../adr/0033-go-tests-use-testify-assert-and-require.md)). Write each check as one `assert` or `require` call, not a hand-written `if` with `t.Errorf`.

**Why:** a one-line check says what the test expects, and testify prints both values and a diff when it fails, so the test needs no message of its own.

- Use `require` when the test can't sensibly go on after a failure: an error from setup, or a check on a value that a later line indexes or dereferences. Use `assert` otherwise, so one run reports every failed check. Where later independent checks should still run, guard only the lines that need the value: `if assert.Len(t, apps, 1) { ... }`.
- Put the expected value first: `assert.Equal(t, want, got)`. Check errors with `require.NoError(t, err)` or `assert.ErrorIs(t, err, ErrX)`.
- Prefer the specific assertion to `assert.True(t, ...)`: `assert.Len`, `assert.Contains`, `assert.ErrorIs`, `assert.Empty`, `assert.JSONEq`. They print the values that failed; `assert.True` only prints "should be true". `assert.True` and `assert.False` are right for a plain bool, such as `res.IsError`, and for a prefix or suffix, which testify has no assertion for: `assert.True(t, strings.HasPrefix(got, want), "got %q", got)`, with a message that prints the value.
- Keep table-driven tests with `t.Run`. Inside a `t.Run` closure, pass that subtest's `t` to every check.
- Write plain test functions. Don't use testify's `suite` package.
- Add a short failure message when the values alone wouldn't say which check failed: in a loop without a subtest, or among several similar checks in one test.
- For a service on an in-memory SQLite store with fakes, use `storetest.NewService` from `internal/storetest` rather than wiring one up again.

godog step functions, in `features/` and in the planned `quality/` suite ([ADR 0030](../adr/0030-quality-requirements-are-godog-scenarios-in-their-own-suite.md)), return errors, because godog needs that, and are outside this convention.

`internal/core/name_test.go` is a worked example; `internal/sqlite/store_test.go` shows `require.NoError` for setup and error assertions such as `assert.ErrorIs`.

## Verify

- No `t.Errorf` or `t.Fatalf` in a check that an `assert` or `require` call could make.
- Expected values come before actual ones.
- No `assert.True` or `assert.False` where a specific assertion fits; a plain bool or a prefix or suffix check with a message that prints the value is fine.
- No `suite` import.
