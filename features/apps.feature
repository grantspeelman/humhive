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
