Feature: A released humhive can't be pointed at fakes
  So that nobody can make my store trust a fake tailnet or fake callers,
  the humhive I install has none of the tests' stand-ins in it.

  @security
  Scenario: A released humhive has no test code in it
    Given humhive is built for release
    When its code is listed
    Then it has no code from any of these packages:
      | humhive/internal/fake      |
      | humhive/internal/storetest |
      | net/http/httptest          |
      | github.com/stretchr/testify/ |
