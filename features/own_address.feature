@pending @S5
Feature: Each app has its own private address
  So that one app can't read another app's saved data or change my apps,
  I want each app at its own address on my tailnet, apart from the store.

  # "apps are served on their own `<slug>-app` names"
  @heard
  Scenario: Each app gets its own address
    Given I have added an app titled "Todo list"
    When I add an app titled "Budget"
    Then "Budget" has its own address named "budget-app"
    And "Todo list" has its own address named "todo-list-app"

  # "apps are served on their own `<slug>-app` names"
  @heard
  Scenario: One app's address doesn't show another app
    Given I have added an app titled "Todo list"
    And I have added an app titled "Budget"
    When I open "Todo list" at "Budget"'s address
    Then "Todo list" isn't there

  # "the old `/apps/<slug>/` links redirect"
  # (that the old link never shows the app at the store's own address is assumed: discovery assumption 10)
  @assumed
  Scenario: An old link to an app leads to its own address
    Given I have added an app titled "Budget"
    When I follow the old link to "Budget"
    Then I end up at "Budget"'s own address
    And "Budget" isn't shown at the store's own address

  # "`/graphql` and the store page answer only on the store's own name"
  @heard
  Scenario: An app's address doesn't answer as the store
    Given I have added an app titled "Budget"
    When I try to manage my apps from "Budget"'s address
    Then the store doesn't answer there

  # "`/graphql` and the store page answer only on the store's own name"
  @heard
  Scenario: The store page isn't shown at an app's address
    Given I have added an app titled "Budget"
    When I open the store page at "Budget"'s address
    Then the store page isn't there
