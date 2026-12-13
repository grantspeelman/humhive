Feature: Apps look like real apps on the phone
  So that the apps Claude builds for me feel like apps,
  I want to add each one to my phone's Home Screen with its own name and icon.

  Scenario: An app can be added to the Home Screen
    When I add an app titled "Monthly Budget Tracker"
    Then "Monthly Budget Tracker" can be added to the Home Screen as "Monthly Budg"
    And "Monthly Budget Tracker" has a 192 and a 512 pixel icon
