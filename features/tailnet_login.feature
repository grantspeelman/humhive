Feature: Log in to put the store on my tailnet
  So that my apps get their addresses,
  I want the store to show me where to log in to Tailscale until it has joined my tailnet.

  Scenario: The store shows the login link until it joins my tailnet
    Given the store hasn't joined my tailnet yet
    And Tailscale asks me to log in at "https://login.tailscale.com/a/test"
    Then the store asks me to log in at "https://login.tailscale.com/a/test"
    When the store joins my tailnet as "humhive.tail-test.ts.net"
    Then the store no longer asks me to log in

  @s8
  Scenario: The store asks me to turn on HTTPS when it's off
    Given HTTPS certificates are off in the tailnet
    When I open the store
    Then the store asks me to turn on HTTPS
