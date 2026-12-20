---
paths: ["features/**"]
---

# Cucumber style

Feature files describe behaviour in the store's own language, one behaviour per scenario, with no GraphQL, HTTP or database details in them. Step definitions call the real GraphQL handler in-process.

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

## Tags

- `@pending` marks a scenario that's written but not built; godog skips it (`Tags: "~@pending"` in `features/features_test.go`).
- `@sN` names the plan slice that builds it; that slice removes `@pending` and defines the steps. `@sN` stays after `@pending` goes, as a record of which slice built the scenario.
- Tag every scenario the user hasn't decided with `@assumed`; an untagged scenario is one the user decided. Remove `@assumed` once the user confirms the scenario. The source of an `@assumed` scenario is recorded in the plan or discovery doc, not in the feature file.

Tags go on the line above `Scenario:`:

```gherkin
  @pending @s2
  Scenario: The admin can update anyone's app
```
