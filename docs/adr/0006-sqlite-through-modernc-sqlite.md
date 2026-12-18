# 6. SQLite through modernc.org/sqlite

Date: 3 Dec 2026

## Status

Accepted

## Context

The store needs a database inside its Go backend. It is built for Linux first and for Windows later, and every line of code is covered by tests.

## Decision

modernc.org/sqlite: pure Go (no C compiler, easy Windows builds), with an in-memory mode for tests.

**Chosen over:** a SQLite driver that needs a C compiler.

## Consequences

App files are stored as SQLite blobs, so tests get storage in memory. Where SQLite sits in the code's layout is in [ADR 0016](0016-ports-and-adapters-with-fakes-and-the-testing-bar.md).

## Source

BRAINSTORM.md, "Libraries" section, row "Database" (now in [Code design](../code-design.md#libraries)); BRAINSTORM.md, "Code design", "Hexagonal layout" (now in [Code design](../code-design.md#hexagonal-layout)).
