Feature: Only the store's own page and the laptop's clients use the store's API
  So that a web page on another site, or an app, can't read or change my apps,
  the store answers its API only for its own page and for clients on my laptop.

  Background:
    Given the store is running

  @security
  Scenario: A page that calls the store by another site's name is turned away
    When a page on another site reaches the store under that site's name
    Then the store answers it with 421 Misdirected Request

  @security
  Scenario: Another site's page can't read my apps through the store's API
    When a page on another site asks the store's API for my apps
    Then the store answers it with 403 Forbidden, saying it needs the header "X-Humhive: 1"

  @security
  Scenario: Another site's page can't add an app to my store
    When a page on another site uploads an app titled "Planted" to the store
    Then the store answers it with 403 Forbidden, saying it needs the header "X-Humhive: 1"
    And "Planted" isn't in my apps

  @security @s5
  Scenario: An app's address can't be used to manage the store
    Given I have added an app titled "Todo list"
    When I try to manage the store from "Todo list"'s own address
    Then the store's API and the store page's files aren't found there, with 404 Not Found
