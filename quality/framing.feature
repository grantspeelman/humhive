Feature: Other sites can't frame the store or its apps, or change what their files are
  So that another site can't trick me into clicking in the store or an app,
  or run one of their files as something else,
  the store forbids framing and says what each file is.

  Background:
    Given the store is running

  @security
  Scenario: Another site can't frame the store page
    When another site's page puts the store page in a frame
    Then every answer carries "X-Frame-Options: DENY"
    And every answer's Content-Security-Policy has "frame-ancestors 'none'"

  @security @s6
  Scenario: Another site can't frame an app
    Given I have added an app titled "Todo list"
    When another site's page puts any of "Todo list"'s files in a frame
    Then every answer carries "X-Frame-Options: DENY"
    And every answer's Content-Security-Policy has "frame-ancestors 'none'"

  @security @s6
  Scenario: An app's files are never run as another type
    Given I have added an app titled "Todo list"
    When the browser loads each of "Todo list"'s files
    Then every answer carries "X-Content-Type-Options: nosniff"
    And every answer names its content type
