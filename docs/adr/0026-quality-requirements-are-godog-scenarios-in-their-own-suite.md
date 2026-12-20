# 26. Quality requirements are godog scenarios in their own suite

Date: 20 Dec 2026

## Status

Accepted

## Context

Humhive's functional requirements are godog scenarios in `features/`, in the store's own language and run through the GraphQL API ([ADR 0005](0005-one-graphql-schema-is-the-api-contract.md), [ADR 0016](0016-ports-and-adapters-with-fakes-and-the-testing-bar.md), [Testing levels](../code-design.md#testing-levels)). Its quality requirements (security, privacy, performance, reliability) have no home of their own. Some sit in ADRs that rest on a quality, such as the offline cache ([ADR 0011](0011-offline-cache-first-then-refresh.md)), no logs to Tailscale ([ADR 0019](0019-the-store-sends-no-logs-to-tailscale.md)) and no outside code on the store page ([ADR 0020](0020-the-store-page-loads-code-and-fonts-only-from-the-store.md)). Others sit in the [threat model](../threat-model.md), and their checks are spread across unit tests.

Common practice names the qualities with [ISO/IEC 25010](https://iso25000.com/index.php/en/iso-25000-standards/iso-25010), writes each as one of the SEI's quality attribute scenarios (source, stimulus, artifact, environment, response, response measure), keeps them in a document such as [arc42's §10 "Quality Requirements"](https://docs.arc42.org/section-10/), and keeps them true with fitness functions (*Building Evolutionary Architectures*, Ford, Parsons and Kua). ADRs record the decisions a quality drives; they don't own the requirement.

A separate quality requirements document would say the same thing as the tests that check it, and the two would drift. Most quality checks also can't be made through the GraphQL API alone: they need the served app's HTTP and headers, a real browser, the built binary, or a static check. This stays inside [ADR 0005](0005-one-graphql-schema-is-the-api-contract.md): the GraphQL API is still the one way into the store.

## Decision

Quality requirements are godog scenarios in their own suite, `quality/`, next to `features/`, with its own run and its own step drivers. When a scenario needs the store's API (deploying an app, sharing it, reading its state), it uses the GraphQL API like every other client. The suite drives the other surfaces directly: the served app's HTTP and headers, a real browser, the built binary, and static checks. It adds no endpoint or side channel into the store of its own.

- A rule a user or the store's API can see, such as who may do what (`features/who_is_calling.feature`, `sharing.feature`, `app_owners.feature`, `tailnet_login.feature`), is a business scenario and stays in `features/`. A property of how the store is built or served, such as headers, the CSP, no outbound calls or timings, is a `quality/` scenario. Nothing is written in both.
- Each scenario is one quality requirement, written to [the Cucumber style](../conventions/cucumber_style.md)'s wording rules (the store's own language, one behaviour per scenario, no comments) but not its GraphQL-only rules, so it may name the measure it checks, such as a header or a timing, and shaped as a quality attribute scenario: Given is the environment, When is the stimulus, Then is the response with its measure.
- Each scenario is tagged with its ISO 25010 quality (`@security`, `@performance`, `@privacy`, `@reliability`, and so on). The tags stand in for arc42's quality tree.
- There is no separate quality requirements document. An ADR that rests on a quality links to the scenario that holds the bar: the ADR keeps the why, the scenario keeps the measure. The threat model keeps explaining the threats and still names each mitigation and whether it is built; it adds a link to the `@security` scenario next to each mitigation that can be tested. A pending or tagged scenario is not protection.
- A quality that is a static check (dependency rules, no outbound endpoints in the binary, maintainability) still gets a scenario, whose steps run that check. A quality that can't be stated as pass or fail isn't a requirement yet.
- When it needs mock services, the suite runs a test build, like the end-to-end `e2e` build. Any hook it needs in the binary sits behind a Go build tag and is never in a release build ([ADR 0016](0016-ports-and-adapters-with-fakes-and-the-testing-bar.md)).
- A new `quality-reviewer`, a sibling of `feature-reviewer`, reviews `quality/`. It checks that each quality requirement in the change is a scenario there, shaped as a quality attribute scenario with a measure in its Then step, tagged with its ISO 25010 quality, in the right suite, written to the Cucumber style's wording rules, and not a thin wrapper around one unit test. `feature-reviewer` keeps `features/` and its rule that scenarios run through GraphQL, and `security-reviewer` still reviews `@security` and `@privacy` scenarios against the threat model.
- The suite runs as its own CI job. `@security` and `@privacy` scenarios always run in the per-PR gate. Only noisy measures, such as timings, may run apart from it.

**Chosen over:** ADRs holding the quality requirements; a separate quality requirements document (arc42 §10, or `docs/quality-requirements.md`), which duplicates the tests; quality scenarios in `features/` through GraphQL; plain unit tests or rake checks with no stated requirement; widening `feature-reviewer` to cover `quality/`, since its remit is business scenarios through GraphQL and quality scenarios need different checks.

## Consequences

Each quality requirement has one source, it is executable, and it is reviewed like any other scenario. A reader finds the measure in the scenario and the reason in the ADR it links to.

The suite needs new step drivers (HTTP, browser, binary, static checks), and these must be built and kept up. Measures such as timings can be flaky, and the extra job adds CI time.

A scenario must state a requirement in its own words. It mustn't become a thin wrapper around one unit test.

Once this ADR is accepted, these need follow-up changes:

- the godog rule in `AGENTS.md`, so it covers quality scenarios in `quality/` as well as business scenarios in `features/`;
- the [Testing levels](../code-design.md#testing-levels) table, with a new level for the quality suite;
- the `quality-reviewer` definition in `.claude/agents/`, its row in [the review process](../review-process.md) table, and its `REVIEWOWNERS` lines for `quality/` and for the code whose qualities it guards (such as the serving code in `internal/web/` and `cmd/`), so a change to headers or the CSP that adds no scenario still reaches it;
- `.claude/agents/feature-reviewer.md`, so it also reports a business behaviour put in `quality/`, while a quality property (headers, the CSP, timings) put in `features/` is `quality-reviewer`'s to report; its `REVIEWOWNERS` globs stay off `quality/`;
- `docs/conventions/cucumber_style.md`: its `paths` widened to `quality/`, and its two GraphQL rules (no GraphQL, HTTP or database details; steps call the GraphQL handler in-process) scoped to `features/`;
- the CI workflow (`.github/workflows/ci.yml`), for the new job;
- whether `quality/` counts toward the 100% Go coverage bar in [ADR 0016](0016-ports-and-adapters-with-fakes-and-the-testing-bar.md) and the Testing levels table;
- the tests that load `testdata/malicious/`, which must keep proving each attempt is blocked, whether or not they move to the quality suite.

## Source

Decided in discussion with the owner on 20 Dec 2026. No plan D-number.
