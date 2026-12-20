Feature: Apps are just for me until I share them with the family
  So that my family can use the apps I share and nothing else,
  I want each app to be Just me or Family, and Just me by default.

  Background:
    Given the store was joined to the tailnet by "Gman"

  @s3
  Scenario: A new app is just for me
    Given I am signed in as "Sam"
    When I add an app titled "Budget"
    Then "Budget" is shared with "Just me"
    And I can open "Budget"

  @s3
  Scenario: Someone else can't open an app that's just for its owner
    Given "Gman" has added an app titled "Budget"
    And I am signed in as "Sam"
    When I open "Budget"
    Then I'm told "not shared with you"
    And "Budget" isn't listed in my apps

  @s3
  Scenario: Sharing my app with the family lets them open it
    Given I am signed in as "Gman"
    And I have added an app titled "Chores"
    When I share "Chores" with "Family"
    Then "Chores" is shared with "Family"
    And "Sam" can open "Chores"
    And "Chores" is listed in "Sam"'s apps

  @s3
  Scenario: Taking my app back to Just me stops the family opening it
    Given "Gman" has added an app titled "Chores"
    And "Gman" has shared "Chores" with "Family"
    And "Gman" has shared "Chores" with "Just me"
    And I am signed in as "Sam"
    When I open "Chores"
    Then I'm told "not shared with you"
    And "Chores" isn't listed in my apps

  @s3
  Scenario: A family app shows who owns it
    Given "Gman" has added an app titled "Chores"
    And "Gman" has shared "Chores" with "Family"
    And I am signed in as "Sam"
    When I look at my apps
    Then "Chores" is listed in my apps as "Chores, by Gman"

  @s3
  Scenario: The admin can open an app that's just for its owner
    Given "Sam" has added an app titled "Budget"
    And I am signed in as "Gman"
    When I open "Budget"
    Then I see "Budget"
    And "Budget" is listed in my apps

  @s3
  Scenario: Someone else can't change who my app is shared with
    Given "Gman" has added an app titled "Chores"
    And "Gman" has shared "Chores" with "Family"
    And I am signed in as "Sam"
    When I try to share "Chores" with "Just me"
    Then I'm told "that app isn't yours; only its owner or the admin can change it"
    And "Chores" is shared with "Family"

  @s3
  Scenario: The admin can change who any app is shared with
    Given "Sam" has added an app titled "Chores"
    And I am signed in as "Gman"
    When I share "Chores" with "Family"
    Then "Chores" is shared with "Family"

  @s3
  Scenario: A family app whose owner has no display name shows their login
    Given "Gman" has no display name in Tailscale
    And "Gman" has added an app titled "Chores"
    And "Gman" has shared "Chores" with "Family"
    And I am signed in as "Sam"
    When I look at my apps
    Then "Chores" is listed in my apps as "Chores, by gman@example.com"
