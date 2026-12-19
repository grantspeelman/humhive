# 16. Ports and adapters with fakes, and the testing bar

Date: 13 Dec 2026

## Status

Accepted

## Context

The project had spent its time on spikes and design, but had no running product. The first build is a running skeleton, which later slices make secure and widen to other platforms and assistants. The question was how much of the planned code design (BRAINSTORM.md, "Code design", now in [Code design](../code-design.md)) the skeleton should follow from the start.

## Decision

The full design from BRAINSTORM ([Code design](../code-design.md)), from the first slice ([D7](../../plans/first-workflow-skeleton.md#decisions)):

- one GraphQL schema for every client (the MCP server and Flutter; that schema is [ADR 0005](0005-one-graphql-schema-is-the-api-contract.md));
- ports with a real adapter and a fake for each external service;
- godog for the business scenarios;
- 100% statement and branch coverage for the Go code;
- 100% line coverage for the Flutter widget tests;
- Playwright for end-to-end tests against the Flutter web build.

The core holds the domain logic, the GraphQL layer and SQLite ([ADR 0006](0006-sqlite-through-modernc-sqlite.md)). App files are stored as SQLite blobs, so the filesystem is not an external service and tests get storage in memory. Everything else sits behind a port with a real adapter and a fake. Each mock service is the Cucumber fake wrapped in a small HTTP control API (reset, add an identity, serve a library), so there is one fake per service and the two test levels cannot drift apart. Mock services and the backend's "point at mocks" settings exist only in test builds (Go build tags), so a released store can never be pointed at a fake. The ports, the testing levels and their coverage bars are in BRAINSTORM.md, "Code design" (now in [Code design](../code-design.md): [Hexagonal layout](../code-design.md#hexagonal-layout), [Testing levels](../code-design.md#testing-levels)).

[D14](../../plans/first-workflow-skeleton.md#decisions) sets the code's layout.

**Chosen over:** Go only with plain tests; ports and 100% without GraphQL or Flutter (D7).

## Consequences

Every new business behaviour gets a godog scenario in `features/`, in the store's own language and run through the GraphQL API, alongside its unit tests, and Flutter or Playwright tests where the change reaches the page (a rule in `AGENTS.md`).

The full code bar can slow the first running loop, so each slice stays thin. If 100% coverage on an adapter turned out to be impractical, it was to be recorded as an open question instead of dropping the slice. None needed it: the stdio MCP transport reached 100% coverage, and the tsnet adapter reached 100% of statements and branches against `testcontrol`, Tailscale's test control server ([tsnet results](../spike-findings.md#tsnet-spike); the first plan's [change log](../../plans/first-workflow-skeleton.md#change-log), S2 and S4).

Spike code is throwaway and outside the 100% rule; it is never part of the store.

## Source

[The first workflow plan](../../plans/first-workflow-skeleton.md#decisions), D7 (D14 stays a D-number; the GraphQL part is in ADR 0005); BRAINSTORM.md, decisions table, row "Code bar".
