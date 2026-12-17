@pending @S1
Feature: The store knows who's calling
  So that the store can keep each person's apps apart,
  I want it to know who I'm signed in as, and who its admin is.

  # "A `me` query returns the caller"
  @heard
  Scenario: The store tells me who I'm signed in as
    Given I am signed in as "sam@example.com"
    When I ask the store who I am
    Then the store says I'm signed in as "sam@example.com"
    And the store says I'm not the admin

  # D9 (delegated, ADR 0024): "`localhost` callers count as the admin"
  @assumed
  Scenario: On the laptop the store runs on, I'm the admin
    Given I am using the store on the laptop it runs on
    When I ask the store who I am
    Then the store says I'm the admin

  # D9 (delegated, ADR 0024): "never by the `Host` header or the remote address"
  @assumed
  Scenario: Pretending to be the laptop from the tailnet doesn't make me the admin
    Given I am signed in as "sam@example.com"
    And my request claims to come from the laptop the store runs on
    When I ask the store who I am
    Then the store says I'm not the admin

  # D9 (delegated, ADR 0024), S1 done check: "the store, restarted after its node is tagged, still knows the admin"
  @assumed
  Scenario: The store still knows its admin after a restart once its node is tagged
    Given the store joined my tailnet with the admin's login
    And the store's node has since been tagged
    And the store has restarted
    And I am signed in as the admin
    When I ask the store who I am
    Then the store says I'm the admin

  # D9 (delegated, ADR 0024): "`localhost` callers count as the admin"
  @assumed
  Scenario: An app I add on the laptop belongs to the admin
    Given I am using the store on the laptop it runs on
    When I add an app titled "Todo list"
    Then "Todo list" belongs to the admin
