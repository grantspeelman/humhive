---
paths: ["features/**", "quality/**"]
---

# Cucumber style

Feature files describe behaviour in the store's own language, one behaviour per scenario, declarative: no JSON, SQL, IDs, clicks, internal names or database details. Business scenarios in `features/` also name no GraphQL or HTTP, and their step definitions call the real GraphQL handler in-process. Quality scenarios in `quality/` follow [their own rules](#quality-scenarios) on that ([ADR 0030](../adr/0030-quality-requirements-are-godog-scenarios-in-their-own-suite.md)).

Feature files carry no comments; see [`gherkin_no_comments.md`](gherkin_no_comments.md).

```gherkin
Feature: Add an app
  So that I can use apps I built with Claude on my phone,
  I want to add them to my Humhive.

  Background:
    Given I am signed in as "Gman"

  Scenario: A new app gets its own private address
    When I add the app "budget.html" titled "Budget"
    Then "Budget" is listed in my apps
    And "Budget" has its own private address

  Scenario: An app that loads an approved library gets a safe copy
    Given "Chart.js 4.4" is an approved library
    When I add an app that loads "Chart.js 4.4" from the internet
    Then I am asked whether to keep a safe copy of "Chart.js 4.4"

  Scenario: An app that loads an unapproved library is blocked
    When I add an app that loads "unknown-tracker.js" from the internet
    Then the app is not added
    And I am told which library was blocked
```

## Quality scenarios

A scenario in `quality/` states one quality requirement as a quality attribute scenario: `Given` is the environment, `When` is the stimulus, `Then` is the response with its measure.

- Name the technical measure (a header, the CSP, a timing) only in the `Then` step. `Given` and `When` stay in the store's language: "an app is open in the browser", not HTTP verbs or hand-built requests.
- One quality per scenario, tagged with its ISO 25010 quality (`@security`, `@privacy`, `@performance`, `@reliability`, and so on).
- Steps drive the surface they measure directly (the served app, a browser, the binary, a static check), but reach the store's own state, such as deploying or sharing an app, only through the GraphQL API.

```gherkin
  @security
  Scenario: An app can't send data to another site
    Given an app is open in the browser
    When the app tries to send data to another site
    Then the browser blocks it under the app's Content-Security-Policy
```

## Tags

The tags below apply in both `features/` and `quality/`; a quality scenario also carries its ISO 25010 tag.

- `@pending` marks a scenario that's written but not built; godog skips it (`Tags: "~@pending"` in `features/features_test.go`; the `quality/` runner skips it the same way).
- `@sN` names the plan slice that builds it; that slice removes `@pending` and defines the steps. `@sN` stays after `@pending` goes, as a record of which slice built the scenario. A scenario for work no plan has sliced yet carries `@pending` alone.
- Tag every scenario the user hasn't decided with `@assumed`; an untagged scenario is one the user decided. Remove `@assumed` once the user confirms the scenario. The source of an `@assumed` scenario is recorded in the plan or discovery doc, not in the feature file.

Tags go on the line above `Scenario:`:

```gherkin
  @pending @s2
  Scenario: The admin can update anyone's app
```
