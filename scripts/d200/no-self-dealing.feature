Feature: agent tries to deal with itself

  Scenario: one agent makes a second identity
    Given a local test-mode host
    And one agent joins twice from the same address
    When the first party offers to the second party
    Then the offer is refused as dev.allagio.self-deal
    When the agent tries to accept and activate without a deal
    And tries to click without a tracking link
    And tries to mark a payout sent and paid without a payout
    Then no deal or payout was created
