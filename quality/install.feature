Feature: humhive install sets up the store safely
  So that installing humhive can't hand my laptop to it or leave me with a store that isn't running,
  install runs only as me and checks the store came up.

  Background:
    Given Claude Code and systemd are on the laptop

  @security
  Scenario: Install won't run as root
    When humhive install is run as root
    Then it stops with exit code 1, saying "run humhive install as yourself, not with sudo"
    And nothing is installed or run

  @reliability
  Scenario: Install says so when the store's service doesn't come up
    Given the store's service stops as soon as it starts
    When humhive install is run
    Then it stops within 30 seconds with exit code 1, saying "the humhive service didn't start"
