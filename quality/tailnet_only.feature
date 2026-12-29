Feature: Nobody off the tailnet reaches the store
  So that only the people on my tailnet can open my apps or change them,
  the store listens only on my laptop and on the tailnet.

  @security
  Scenario: The store won't listen where the network can reach it
    When the store is started to listen on every network address of the laptop
    Then it refuses to start, exiting with code 2, and nothing listens there
