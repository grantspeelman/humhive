# 26. Schema migrations with goose

Date: 20 Dec 2026

## Status

Accepted

## Context

The family plan's S1 added the store's first schema change: an owner on every app and an `admin` table. It was first written by hand, as numbered steps counted in SQLite's `PRAGMA user_version`. The user then asked to use an open-source library instead, as AGENTS.md asks before we build our own.

## Decision

D12: the store migrates its SQLite schema with [pressly/goose](https://github.com/pressly/goose) v3, through `database/sql` on the pure-Go modernc.org/sqlite driver ([ADR 0006](0006-sqlite-through-modernc-sqlite.md)). It uses goose's Provider API with the global registry turned off, so there's no package-level state. The migrations are built into the binary (numbered SQL files, and Go migrations where SQL can't express a step, such as adding a column only if it's missing) and run when the store opens its database. goose keeps its version in its own `goose_db_version` table.

**Chosen over:** golang-migrate (its main SQLite driver needs cgo, which ADR 0006 rules out, and its modernc driver is less used and brings more dependencies); keeping the hand-written `user_version` steps; heavier tools such as Atlas and sql-migrate.

## Consequences

Every database carries goose's version table and numbering, so moving to another tool later needs a migration that takes them over. Migration 00002 already takes over databases the hand-written build moved to `user_version` 1.

It adds goose and two small MIT modules, mfridman/interpolate and go.uber.org/multierr. goose's other database drivers are not built in.

## Source

[The family security plan](../../plans/family-security-layers.md#decisions), D12.
