Feature: The store works whatever apps do with cookies
  So that an app can't sign me out or break the store,
  the store needs no cookies and copes with a full cookie jar.

  @security @s7
  Scenario: The store sets no cookies
    Given the store is running
    And I have added an app titled "Todo list"
    When I open the store page, its API and "Todo list" at each of their addresses
    Then no answer sets a cookie

  @security @pending @s7
  Scenario: The store works with a flooded cookie jar
    Given an app has filled the browser's cookie jar with 180 cookies of 4 KB each
    When I open the store page and another app
    Then both load, and I'm still signed in as myself

  @security @pending @s7
  Scenario: The store works with cookies blocked
    Given the browser blocks every cookie
    When I open the store page and an app
    Then both load, and I'm still signed in as myself
