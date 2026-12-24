Feature: Marketplace browse

  Scenario: visitor finds a dev-tools offer by search
    Given the marketplace lists a developer tools offer
    When the visitor searches for hosting
    Then that offer is in the results and offers from other categories are not

  Scenario: visitor opens an offer page
    Given the marketplace lists an offer
    When the visitor opens that offer
    Then the page shows the maker, the terms, the quote, and how an agent takes it
