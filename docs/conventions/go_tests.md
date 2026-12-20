---
paths: ["**/*_test.go"]
---

# Write Go test checks with testify's assert and require

Go tests use [testify](https://github.com/stretchr/testify) ([ADR 0030](../adr/0030-go-tests-use-testify-assert-and-require.md)). Write each check as one `assert` or `require` call, not a hand-written `if` with `t.Errorf`.

**Why:** a one-line check says what the test expects, and testify prints both values and a diff when it fails, so the test needs no message of its own.

- Use `require` when the test can't sensibly go on after a failure: an error from setup, or a nil check before dereferencing. Use `assert` otherwise, so one run reports every failed check.
- Put the expected value first: `assert.Equal(t, want, got)`. Check errors with `require.NoError(t, err)` or `assert.ErrorIs(t, err, ErrX)`.
- Prefer the specific assertion to `assert.True(t, ...)`: `assert.Len`, `assert.Contains`, `assert.ErrorIs`, `assert.Empty`, `assert.JSONEq`. They print the values that failed; `assert.True` only prints "should be true".
- Keep table-driven tests with `t.Run`. Inside a `t.Run` closure, pass that subtest's `t` to every check.
- Write plain test functions. Don't use testify's `suite` package.
- Add a failure message only when the values alone wouldn't explain the failure, such as which loop item failed when there is no subtest name.

`internal/core/name_test.go` is a worked example.

## Verify

- No `t.Errorf` or `t.Fatalf` in a check that an `assert` or `require` call could make.
- Expected values come before actual ones.
- No `assert.True` or `assert.False` where a specific assertion fits.
- No `suite` import.
