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

    Given a second owner with independent lineage joins from the same address
    When the parties offer, accept and activate a shared-address deal
    And the agent clicks its own tracked link
    Then the own click is test and no human click or payout is counted
    When an independent visitor supplies a qualifying click
    And the parties try to mark the held payout sent and paid
    Then the payout is still held for review and does not count as earnings
