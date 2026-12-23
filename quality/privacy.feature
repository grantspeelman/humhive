Feature: The store keeps what I do to itself
  So that nobody outside my tailnet learns what apps I have or how I use them,
  the store tells Tailscale and the wider internet nothing it doesn't have to.

  @privacy
  Scenario: The store sends no logs to Tailscale
    Given the laptop has a proxy to the internet that records where each connection through it goes
    When the store starts and tries to join Tailscale for 5 seconds
    Then it has tried Tailscale's control server, "controlplane.tailscale.com", but never "log.tailscale.com"

  @privacy @pending
  Scenario: No app's name is ever in a public certificate log
    Given the store has joined my tailnet
    When I add an app titled "Budget"
    Then no certificate the store asks for names "Budget", only the store's own name

