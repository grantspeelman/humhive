Feature: The store knows who is calling
  So that each person in my family gets their own apps,
  I want the store to know who each caller is, and who its admin is.

  Background:
    Given the store was joined to the tailnet by "Gman"

  @s1
  Scenario: The store knows who I'm signed in as
    Given I am signed in as "Sam"
    When I open the store
    Then the store shows I'm signed in as "Sam"
    And I am not the admin

  @s1
  Scenario: The person who joined the store to the tailnet is its admin
    Given I am signed in as "Gman"
    When I open the store
    Then the store shows I'm signed in as "Gman"
    And I am the admin

  @s1
  Scenario: On the store's own laptop I'm the admin
    When I open the store on its own laptop
    Then I am the admin

  @s1
  Scenario Outline: Someone on the tailnet isn't the admin just because their request looks local
    Given I am signed in as "Sam"
    When I open the store over the tailnet, <looking local>
    Then I am not the admin

    Examples:
      | looking local                                |
      | naming the store's laptop as its address     |
      | coming from the laptop's own network address |

  @assumed @s1
  Scenario Outline: A caller the store can't identify gets nothing
    Given I am on the tailnet <unidentified>
    When I open the store
    Then I'm told "the store can't tell who you are"
    And I am not the admin

    Examples:
      | unidentified                        |
      | from a device Tailscale can't place |
      | from a tagged device with no login  |

  @assumed @s2
  Scenario Outline: A caller the store can't identify can't change an app
    Given "Gman" has added an app titled "Todo list"
    And I am on the tailnet from a device Tailscale can't place
    When I try to <change>
    Then I'm told "the store can't tell who you are"
    And "Todo list" is unchanged

    Examples:
      | change                                                  |
      | deploy an app titled "Chores" with the slug "todo-list" |
      | remove the app with the slug "todo-list"                |

  @assumed @s3
  Scenario: A caller the store can't identify can't open an app
    Given "Gman" has added an app titled "Chores"
    And "Gman" has shared "Chores" with "Family"
    And I am on the tailnet from a device Tailscale can't place
    When I open "Chores"
    Then I'm told "the store can't tell who you are"

  @s1
  Scenario: The store still knows its admin after it is tagged and restarted
    Given the store has been tagged and restarted
    And I am signed in as "Gman"
    When I open the store
    Then I am the admin
