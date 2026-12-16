Feature: Apps can be updated and removed
  So that I can ask Claude to change an app, or take away one I'm done with,
  I want an update to keep the app's address, and a removed app to be gone.

  Scenario: Deploying with a slug keeps the link
    Given I have added an app titled "Todo list"
    When I deploy an app titled "Chores" with the slug "todo-list"
    Then "Chores" is listed in my apps
    And "Todo list" isn't listed in my apps
    And "Chores" has the address "https://humhive.tail-test.ts.net/apps/todo-list/"
    And opening "https://humhive.tail-test.ts.net/apps/todo-list/" shows "Chores"

  Scenario: An unknown slug is an error
    When I try to deploy an app titled "Chores" with the slug "todo-list"
    Then I'm told "no app with that slug; omit slug to create one"
    And "Chores" isn't listed in my apps

  Scenario: Remove takes it off the list
    Given I have added an app titled "Todo list"
    And I have added an app titled "Notes"
    When I remove the app with the slug "todo-list"
    Then "Todo list" isn't listed in my apps
    And "Notes" is listed in my apps
    And opening "https://humhive.tail-test.ts.net/apps/todo-list/" finds nothing
