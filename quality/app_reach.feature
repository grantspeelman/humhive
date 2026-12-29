Feature: An app reaches only its own address
  So that an app can't send what I type in it to anyone,
  the store tells the browser to keep each app to its own address.

  @security @s6
  Scenario: An app can't load from or send to another site
    Given the store is running
    And I have added an app titled "Todo list"
    When "Todo list" is opened
    Then its page's Content-Security-Policy lets it load from and send to only its own address
    And the page it's sent runs no inline script

  @security @pending
  Scenario: An app can't leave its frame
    Given an app is open in the browser
    When it tries to navigate the top page, open a pop-up or start a download
    Then the browser blocks each under the app frame's sandbox

  @security @pending
  Scenario: Only the app's own frame can save a backup
    Given an app is open in the browser
    When it asks to save a backup
    Then the store saves at most one file per tap, of at most 5 MiB, named by the store

  @security @pending
  Scenario: An app only runs library code whose hash was pinned
    Given an app that loads an approved library
    When the app is opened
    Then the browser runs the library only if it matches the hash the store pinned
