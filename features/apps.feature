Feature: Apps get their own address
  So that I can open the apps Claude builds for me, on my laptop and my phone,
  I want each app I add to have its own address on my tailnet.

  Scenario: A new app gets its own address
    When I add an app titled "Todo list"
    Then "Todo list" is listed in my apps
    And "Todo list" has the address "https://humhive.tail-test.ts.net/apps/todo-list/"
    And opening "https://humhive.tail-test.ts.net/apps/todo-list/" shows "Todo list"

  Scenario: An app added before the store joins my tailnet gets its address once it has
    Given the store hasn't joined my tailnet yet
    When I add an app titled "Todo list"
    Then "Todo list" is listed in my apps
    And "Todo list" has no address yet
    When the store joins my tailnet as "humhive.tail-test.ts.net"
    Then "Todo list" has the address "https://humhive.tail-test.ts.net/apps/todo-list/"

  # "apps are served on their own <slug>-app names (or the S4 fallback)"
  @heard @pending @s5
  Scenario: Each app gets an address of its own, apart from the store's
    Given I have added an app titled "Notes"
    When I add an app titled "Todo list"
    Then "Todo list" has an address apart from the store's and from "Notes"'s
    And opening "Todo list" at its own address shows "Todo list"

  # "the old /apps/<slug>/ links redirect"
  @heard @pending @s5
  Scenario: An old link still finds the app
    Given I have added an app titled "Todo list"
    When I open "https://humhive.tail-test.ts.net/apps/todo-list/"
    Then I'm sent on to "Todo list" at its own address

  # "/graphql and the store page answer only on the store's own name"
  @heard @pending @s5
  Scenario: An app's address can't be used to manage the store
    Given I have added an app titled "Todo list"
    When I try to manage the store from "Todo list"'s own address
    Then the store isn't found there
