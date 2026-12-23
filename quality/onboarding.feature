Feature: Setting up stays simple
  So that someone who isn't technical can start using Humhive,
  setting it up takes a handful of steps at most.

  @usability @pending @s8
  Scenario: Setting up and letting someone in stay a handful of steps
    Given the store is installed and has joined my tailnet
    When I let someone in
    Then it takes one install command, one QR code, at most one question and at most one click in Tailscale's admin console per person
