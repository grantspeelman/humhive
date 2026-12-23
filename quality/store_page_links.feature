Feature: The store page sends me only to Tailscale
  So that a link on the store page can't take me to a site posing as Tailscale,
  the store page links outside the store only to Tailscale's own site.

  @security @pending @s8
  Scenario: The store page only ever offers links to Tailscale's own site
    Given the store page is open
    When I look at every link it offers outside the store
    Then each is an https link on Tailscale's own login or admin host
