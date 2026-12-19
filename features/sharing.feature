@pending @S3
Feature: Apps are Just me until shared with the family
  So that my family only sees the apps I mean them to,
  I want each app kept to just me until I share it with the family.

  # D10 (delegated): "Just me; the owner switches an app to Family"
  @assumed
  Scenario: A new app is Just me
    Given I am signed in as "sam@example.com"
    When I add an app titled "Budget"
    Then "Budget" is Just me

  # "gets "not shared with you" on a Just me app"
  @heard
  Scenario: Someone else's Just me app isn't shared with me
    Given "alex@example.com" has added an app titled "Budget"
    And I am signed in as "sam@example.com"
    When I open "Budget"
    Then I'm told "Budget" isn't shared with me

  # "The store refuses to serve a Just me app to anyone but its owner and the admin"
  @heard
  Scenario: The owner opens their own Just me app
    Given I am signed in as "alex@example.com"
    And I have added an app titled "Budget"
    When I open "Budget"
    Then I see "Budget"

  # "The store refuses to serve a Just me app to anyone but its owner and the admin"
  @heard
  Scenario: The admin can open anyone's Just me app
    Given "alex@example.com" has added an app titled "Budget"
    And I am signed in as the admin
    When I open "Budget"
    Then I see "Budget"

  # "it must check the caller on every request, apps and API alike"
  @assumed
  Scenario: Someone else's Just me app can't be added to my Home Screen
    Given "alex@example.com" has added an app titled "Budget"
    And I am signed in as "sam@example.com"
    When I try to add "Budget" to my Home Screen
    Then I'm told "Budget" isn't shared with me
    And I don't get "Budget"'s Home Screen name or icons

  # D10 (delegated): "Just me; the owner switches an app to Family"
  @assumed
  Scenario: The owner shares an app with the family
    Given I am signed in as "alex@example.com"
    And I have added an app titled "Budget"
    When I share "Budget" with the family
    Then "sam@example.com" can open "Budget"

  # D10 (delegated): "Just me; the owner switches an app to Family"
  @assumed
  Scenario: The owner makes a Family app Just me again
    Given I am signed in as "alex@example.com"
    And I have added an app titled "Budget"
    And I have shared "Budget" with the family
    When I make "Budget" Just me
    Then "sam@example.com" is told "Budget" isn't shared with them

  # "`apps` lists only apps the caller can open"
  @heard
  Scenario: My apps list shows only the apps I can open
    Given "alex@example.com" has added an app titled "Budget"
    And "alex@example.com" has added an app titled "Chores"
    And "alex@example.com" has shared "Chores" with the family
    And I am signed in as "sam@example.com"
    When I look at my apps
    Then "Chores" is listed in my apps
    And "Budget" isn't listed in my apps

  # "only they can update it, remove it or change its sharing"
  @heard
  Scenario: Only the owner changes who an app is shared with
    Given "alex@example.com" has added an app titled "Budget"
    And I am signed in as "sam@example.com"
    When I try to share "Budget" with the family
    Then I'm told the app isn't mine
    And "Budget" is Just me

  # "The admin can do all of that on any app"
  @heard
  Scenario: The admin can change who anyone's app is shared with
    Given "alex@example.com" has added an app titled "Budget"
    And I am signed in as the admin
    When I share "Budget" with the family
    Then "sam@example.com" can open "Budget"
