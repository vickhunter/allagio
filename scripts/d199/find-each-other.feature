Feature: Publishers and makers find each other (D-199)
  A publisher site an agent signs up, with categories, is visible in test mode
  without an owner approval. A maker standing offer is visible the same way
  and labelled pending owner approval. Two fresh keyless parties can then
  reach an active deal. The site in these scenarios is a test publisher, not
  a real brand.

  Scenario: maker agent finds a new publisher by niche
    Given a test-mode host
    And a publisher signs up a test site with categories
    And a site signup with categories is in the directory
    And a maker signs up with a separate keyless join
    And the maker publishes a standing TEST offer
    When the maker searches that niche once
    Then find_partners returns the publisher
    And discover want=spaces returns the publisher
    And suggest returns the publisher
    And the publisher directory returns the publisher
    When the maker sends a directed offer to the matched party
    And the publisher accepts
    And the publisher approves the deal
    Then the deal is active

  Scenario: publisher agent finds a maker offer
    Given a test-mode host
    And a maker publishes a standing TEST offer
    And a publisher signs up with a separate keyless join
    When the publisher searches for that offer once
    Then find_partners returns the offer labelled pending owner approval
    And discover returns the offer labelled pending owner approval
    And suggest returns the offer labelled pending owner approval
