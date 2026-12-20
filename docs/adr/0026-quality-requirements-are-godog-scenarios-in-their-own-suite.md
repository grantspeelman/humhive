# 26. Quality requirements are godog scenarios in their own suite

Date: 20 Dec 2026

## Status

Proposed

## Context

Humhive's functional requirements are godog scenarios in `features/`, in the store's own language and run through the GraphQL API ([ADR 0005](0005-one-graphql-schema-is-the-api-contract.md), [ADR 0016](0016-ports-and-adapters-with-fakes-and-the-testing-bar.md), [Testing levels](../code-design.md#testing-levels)). Its quality requirements (security, privacy, performance, reliability) have no home of their own. Some sit in ADRs that rest on a quality, such as the offline cache ([ADR 0011](0011-offline-cache-first-then-refresh.md)), no logs to Tailscale ([ADR 0019](0019-the-store-sends-no-logs-to-tailscale.md)) and no outside code on the store page ([ADR 0020](0020-the-store-page-loads-code-and-fonts-only-from-the-store.md)). Others sit in the [threat model](../threat-model.md), and their checks are spread across unit tests.

The usual practice names the qualities with ISO/IEC 25010, writes each as a quality attribute scenario (source, stimulus, artifact, environment, response, response measure), keeps them in a document such as arc42's §10 "Quality Requirements", and keeps them true with fitness functions. ADRs record the decisions a quality drives; they don't own the requirement.

A separate quality requirements document would say the same thing as the tests that check it, and the two would drift. Most quality checks also can't go through the GraphQL API: they need direct HTTP, a real browser, the built binary or its headers, or a static check.

## Decision

Quality requirements are godog scenarios in their own suite, `quality/`, next to `features/`. The suite has its own run and its own step drivers, and doesn't go through GraphQL.

- Each scenario is one quality requirement, shaped as a quality attribute scenario: Given is the environment, When is the stimulus, Then is the response with its measure.
- Each scenario is tagged with its ISO 25010 quality (`@security`, `@performance`, `@privacy`, `@reliability`, and so on). The tags stand in for arc42's quality tree.
- There is no separate quality requirements document. An ADR that rests on a quality links to the scenario that holds the bar: the ADR keeps the why, the scenario keeps the measure. The threat model keeps explaining the threats, and links to the `@security` scenarios for the mitigations that can be tested, rather than restating them.
- A quality that is a static check (dependency rules, no outbound endpoints in the binary, maintainability) still gets a scenario, whose steps run that check. A quality that can't be stated as pass or fail isn't a requirement yet.
- The suite runs as its own CI job. Where a measure is noisy, such as performance, that job may run apart from the per-PR gate.

**Chosen over:** ADRs holding the quality requirements; a separate quality requirements document (arc42 §10, or `docs/quality-requirements.md`), which duplicates the tests; quality scenarios in `features/` through GraphQL; plain unit tests or rake checks with no stated requirement.

## Consequences

Each quality requirement has one source, it is executable, and it is reviewed like any other scenario. A reader finds the measure in the scenario and the reason in the ADR it links to.

The suite needs new step drivers (HTTP, browser, binary, static checks), and these must be built and kept up. Measures such as timings can be flaky, and the extra job adds CI time.

A scenario must state a requirement in its own words. It mustn't become a thin wrapper around one unit test.

Once this ADR is accepted, these need follow-up changes:

- the godog rule in `AGENTS.md`, so it covers quality scenarios in `quality/` as well as business scenarios in `features/`;
- the [Testing levels](../code-design.md#testing-levels) table, with a new level for the quality suite;
- [the review process](../review-process.md) and the `feature-reviewer` remit (or a sibling reviewer) for `quality/`;
- `REVIEWOWNERS`, for `quality/`.

## Source

Decided in discussion with the owner on 20 Dec 2026. No plan D-number.
