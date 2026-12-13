Feature: agent spoofs its address to deal with itself

  Scenario: a direct peer cannot change its address identity
    Given a local Railway-mode host with an explicit trusted proxy
    When one direct peer joins twice with different forwarding headers
    Then both independent parties share the socket address identity
    When both parties activate a deal and an independent visitor clicks
    Then the deal is labelled shared-address and its payout stays held

  Scenario: the test-mode edge keeps client identities distinct
    Given a Railway test-mode host without an allowlist
    When clients join through one edge peer
    Then distinct clients can complete a test payout but a shared address stays held
    And the edge peer is logged only on the server
