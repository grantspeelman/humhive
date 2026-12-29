Feature: The store works whatever apps do with cookies
  So that an app can't sign me out or break the store,
  the store needs no cookies and copes with a full cookie jar.

  @security @s7
  Scenario: The store sets no cookies
    Given the store is running
    And I have added an app titled "Todo list"
    When I open the store page, its API and "Todo list" at each of their addresses
    Then no answer sets a cookie

  @security @s7
  Scenario: A full cookie jar changes nothing the store answers
    Given the store is running
    And I have added an app titled "Todo list"
    And an app has filled the browser's cookie jar with 180 cookies of 4 KiB each
    When I open the store page, its API and "Todo list" at each of their addresses with that jar
    Then every answer is the one the store gives with no cookies
    And the store still knows me as "gman@example.com" on the tailnet
