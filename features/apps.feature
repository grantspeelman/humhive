Feature: Apps get their own address
  So that I can open the apps Claude builds for me, on my laptop and my phone,
  I want each app I add to have its own address on my tailnet.

  Scenario: A new app gets its own address
    When I add an app titled "Todo list"
    Then "Todo list" is listed in my apps
    And "Todo list" has the address "https://humhive.tail-test.ts.net:8400/"
    And opening "https://humhive.tail-test.ts.net:8400/" shows "Todo list"

  Scenario: An app added before the store joins my tailnet gets its address once it has
    Given the store hasn't joined my tailnet yet
    When I add an app titled "Todo list"
    Then "Todo list" is listed in my apps
    And "Todo list" has no address yet
    When the store joins my tailnet as "humhive.tail-test.ts.net"
    Then "Todo list" has the address "https://humhive.tail-test.ts.net:8400/"

  @s5
  Scenario: Each app gets an address of its own, apart from the store's
    Given I have added an app titled "Notes"
    When I add an app titled "Todo list"
    Then "Todo list" has an address apart from the store's and from "Notes"'s
    And opening "Todo list" at its own address shows "Todo list"

  @s5
  Scenario: An old link still finds the app
    Given I have added an app titled "Todo list"
    When I open "https://humhive.tail-test.ts.net/apps/todo-list/"
    Then I'm sent on to "Todo list" at its own address

  @s5
  Scenario: An old link to an app that isn't shared with me doesn't send me on to it
    Given "Gman" has added an app titled "Budget"
    And I am signed in as "Sam"
    When I open "https://humhive.tail-test.ts.net/apps/budget/"
    Then I'm told "not shared with you"
    And I'm not sent on to "Budget"

  @s5
  Scenario: An old link to an app the store doesn't have finds nothing
    Given I have added an app titled "Todo list"
    And I have removed the app with the slug "todo-list"
    When I open "https://humhive.tail-test.ts.net/apps/todo-list/"
    Then nothing is found there

  @s5
  Scenario: An old link opened before the store joins my tailnet says where the app will open
    Given the store hasn't joined my tailnet yet
    And I have added an app titled "Todo list"
    When I open "http://localhost:4747/apps/todo-list/" on the store's laptop
    Then I'm told "this app opens at its own address on your tailnet, once the store has joined it. Log in to Tailscale from the store page here first."

  @s5
  Scenario: On the store's laptop an old link sends me on to the app's own address
    Given I have added an app titled "Todo list"
    When I open "http://localhost:4747/apps/todo-list/" on the store's laptop
    Then I'm sent on to "Todo list" at its own address

  @s5
  Scenario: An app's address can't be used to manage the store
    Given I have added an app titled "Todo list"
    When I try to manage the store from "Todo list"'s own address
    Then the store isn't found there

  @s5
  Scenario: A removed app's address is never given to a later app
    Given I have added an app titled "Todo list"
    And I have removed the app with the slug "todo-list"
    When I add an app titled "Todo list"
    Then "Todo list" has the address "https://humhive.tail-test.ts.net:8401/"
    And opening "https://humhive.tail-test.ts.net:8400/" finds nothing

  @assumed @s5
  Scenario: The store refuses a new app once every app address is given out
    Given every app address has been given to an app that's since been removed
    When I try to add an app titled "Todo list"
    Then I'm told "the store has given out every app address it has (ports 8400 to 8999) and never gives one out twice, so it can't add a new app, even after removing one; replace an app you no longer need instead, by updating it with the new app"
    And "Todo list" isn't listed in my apps
