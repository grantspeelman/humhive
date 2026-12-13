Feature: Apps get their own address
  So that I can open the apps Claude builds for me,
  I want each app I add to have its own address.

  Scenario: A new app gets its own address
    When I add an app titled "Todo list"
    Then "Todo list" is listed in my apps
    And "Todo list" has the address "http://localhost:4747/apps/todo-list/"
    And opening "http://localhost:4747/apps/todo-list/" shows "Todo list"
