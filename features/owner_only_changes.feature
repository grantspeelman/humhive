@pending @S2
Feature: Only an app's owner changes it
  So that no one else can change or take away the apps I've added,
  I want only me, or the admin, to update or remove them.

  # "A new deploy from an identified caller makes them the owner"
  @heard
  Scenario: A family member's new app is theirs
    Given I am signed in as "sam@example.com"
    When I add an app titled "Budget"
    Then "Budget" belongs to "sam@example.com"

  # "only they can update it"
  @heard
  Scenario: The owner updates their own app
    Given I am signed in as "sam@example.com"
    And I have added an app titled "Budget"
    When I deploy an app titled "Family budget" with the slug "budget"
    Then "Family budget" is listed in my apps
    And "Budget" isn't listed in my apps

  # "anyone else is told the app isn't theirs"
  @heard
  Scenario: A family member can't remove someone else's app
    Given "alex@example.com" has added an app titled "Budget"
    And I am signed in as "sam@example.com"
    When I try to remove the app with the slug "budget"
    Then I'm told the app isn't mine
    And "Budget" belongs to "alex@example.com"

  # "updating, removing and redeploying an app by slug work only for its owner or the admin"
  @heard
  Scenario: A family member can't deploy over someone else's app
    Given "alex@example.com" has added an app titled "Budget"
    And I am signed in as "sam@example.com"
    When I try to deploy an app titled "My budget" with the slug "budget"
    Then I'm told the app isn't mine
    And "Budget" belongs to "alex@example.com"

  # "updating, removing and redeploying an app by slug work only for its owner or the admin"
  # (the app staying its owner's is assumed)
  @assumed
  Scenario: The admin can update anyone's app
    Given "sam@example.com" has added an app titled "Budget"
    And I am signed in as the admin
    When I deploy an app titled "Family budget" with the slug "budget"
    Then "Family budget" is listed in my apps
    And "Family budget" belongs to "sam@example.com"

  # "The admin can do all of that on any app"
  @heard
  Scenario: The admin can remove anyone's app
    Given "sam@example.com" has added an app titled "Budget"
    And I am signed in as the admin
    When I remove the app with the slug "budget"
    Then "Budget" isn't listed in my apps
