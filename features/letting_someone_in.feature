Feature: Let someone in
  So that my family can use the apps I share without touching Tailscale's settings,
  I want the store to walk me through inviting each person, one step at a time.

  Background:
    Given the store was joined to the tailnet by "Gman"

  @s8
  Scenario: Letting someone in starts at Tailscale's invite page
    Given I am signed in as "Gman"
    When I start letting someone in
    Then I'm taken to Tailscale's page for inviting people

  @s8
  Scenario: Once their phone joins, I'm shown the store page's QR code
    Given I am signed in as "Gman"
    And I have started letting someone in
    When "Sam"'s phone joins the tailnet
    Then I'm shown a QR code for the store page

  @assumed @s8
  Scenario: I'm told who joined
    Given I am signed in as "Gman"
    And I have started letting someone in
    When "Sam"'s phone joins the tailnet
    Then I'm told "Sam" has joined

  @assumed @s8
  Scenario: Until someone joins, I'm told the store is waiting and can start over
    Given I am signed in as "Gman"
    And I have started letting someone in
    And nobody has joined yet
    When I look at the store page
    Then I'm told the store is waiting for them to join
    And I can start letting someone in again

  @assumed @s8
  Scenario: If someone I didn't expect joins, I'm shown how to remove them
    Given I am signed in as "Gman"
    And I have started letting someone in
    When "Alex"'s phone joins the tailnet
    Then I'm given Tailscale's link to remove "Alex"

  @s8
  Scenario: While I wait, I'm told to approve them on Tailscale's Users page
    Given I am signed in as "Gman"
    And I have started letting someone in
    And nobody has joined yet
    When I look at the store page
    Then I'm told to approve them on Tailscale's Users page

  @s8
  Scenario: An app shared later is listed in their apps on the store page
    Given "Sam" has opened the store page
    And "Gman" has added an app titled "Chores"
    When "Gman" shares "Chores" with "Family"
    Then "Chores" is listed in "Sam"'s apps

  @assumed @s8
  Scenario: Only the admin can let someone in
    Given I am signed in as "Sam"
    When I try to start letting someone in
    Then I'm told "only the admin can let someone in"

  @assumed @s8
  Scenario: I'm offered one click to turn on HTTPS when it's off
    Given HTTPS certificates are off in the tailnet
    And I am signed in as "Gman"
    When I start letting someone in
    Then I'm offered one click to turn on HTTPS
