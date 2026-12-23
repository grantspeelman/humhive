Feature: The store keeps working, and says so when it can't
  So that my apps stay where I left them,
  the store keeps its data safe and stops with a clear message rather than limping on.

  @reliability
  Scenario: The store stops with a message when it can't join the tailnet
    Given the store can't keep its Tailscale state
    When the store starts
    Then it stops within 30 seconds with exit code 1, saying "humhive serve: on the tailnet:"

  @reliability
  Scenario: Apps from an older store survive its upgrade
    Given a store database from before apps had owners holds the apps "Notes" and "Todo list"
    When the store opens it
    Then "Notes" and "Todo list" are listed, each opening with the page it had

  @reliability
  Scenario: The store refuses an upload over 10 MiB
    Given the store is running
    When I add an app titled "Huge" of 10 MiB and one byte
    Then the store refuses it
    And "Huge" isn't in my apps

  @reliability
  Scenario: The assistant can't send an app over 8 MiB
    Given the store is running
    When the assistant deploys an app titled "Big" of 8 MiB and one byte with humhive mcp
    Then humhive mcp refuses it, saying it's over the limit of 8 MiB
    And "Big" isn't in my apps

  @reliability @pending
  Scenario: The store holds 300 apps
    Given the store holds 300 apps, each with its wrapper and frame
    When I try to add a 301st app
    Then the store refuses it with a message saying it has no app address left
    And all 300 apps still open

  @reliability @pending
  Scenario: The store comes back after a crash without a new login
    Given the store has joined my tailnet and holds "Todo list"
    When the store's process dies
    Then within 60 seconds "Todo list" opens again, with no new Tailscale login

  @reliability @pending
  Scenario: An installed app opens while the store's laptop is asleep
    Given "Todo list" is installed on my phone
    When I open "Todo list" while the store never answers
    Then it opens in under 3 seconds

  @reliability @pending
  Scenario: A cached app is always whole and its own
    Given "Todo list" is installed on my phone
    When the store errors while the app refreshes its cache
    Then the app opens from its cache, never as a partial file or another app's file
