Feature: Only an app's owner can change it
  So that nobody in my family can break or take away someone else's app,
  I want only the person who added an app, or the admin, to change it.

  Background:
    Given the store was joined to the tailnet by "Gman"

  # "The person who deployed it owns it; only they can update it, remove it or change its sharing"
  @heard @pending @s2
  Scenario: An app I add belongs to me
    Given I am signed in as "Sam"
    When I add an app titled "Todo list"
    Then "Todo list" belongs to "Sam"

  @heard @pending @s2
  Scenario: I can update my own app
    Given I am signed in as "Sam"
    And I have added an app titled "Todo list"
    When I deploy an app titled "Chores" with the slug "todo-list"
    Then "Chores" is listed in my apps

  @heard @pending @s2
  Scenario: I can remove my own app
    Given I am signed in as "Sam"
    And I have added an app titled "Todo list"
    When I remove the app with the slug "todo-list"
    Then "Todo list" isn't listed in my apps

  # "only they can update it, remove it or change its sharing"
  # "Keep the proposal": the owner confirmed this refusal wording
  @heard @pending @s2
  Scenario: Someone else can't update my app
    Given "Gman" has added an app titled "Todo list"
    And I am signed in as "Sam"
    When I try to deploy an app titled "Chores" with the slug "todo-list"
    Then I'm told "that app isn't yours; only its owner or the admin can change it"
    And "Todo list" is unchanged

  # "only they can update it, remove it or change its sharing"
  # "Keep the proposal": the owner confirmed this refusal wording
  @heard @pending @s2
  Scenario: Someone else can't remove my app
    Given "Gman" has added an app titled "Todo list"
    And I am signed in as "Sam"
    When I try to remove the app with the slug "todo-list"
    Then I'm told "that app isn't yours; only its owner or the admin can change it"
    And "Todo list" is unchanged

  # "The admin can do all of that on any app"
  @heard @pending @s2
  Scenario: The admin can update anyone's app
    Given "Sam" has added an app titled "Todo list"
    And I am signed in as "Gman"
    When I deploy an app titled "Chores" with the slug "todo-list"
    Then "Chores" is listed in my apps

  @heard @pending @s2
  Scenario: The admin can remove anyone's app
    Given "Sam" has added an app titled "Todo list"
    And I am signed in as "Gman"
    When I remove the app with the slug "todo-list"
    Then "Todo list" isn't listed in my apps

  # "records an owner for every app (existing apps go to the admin)"
  @heard @pending @s1
  Scenario: Apps added before the store knew who was calling belong to the admin
    Given an app titled "Todo list" was added before apps had owners
    When the store starts
    Then "Todo list" belongs to "Gman"
