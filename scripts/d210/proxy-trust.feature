Feature: agent spoofs its address to deal with itself

  Scenario: a direct peer cannot change its address identity
    Given a local Railway-mode host with no trusted proxy configured
    When one direct peer joins twice with different forwarding headers
    Then both independent parties share the socket address identity
    When both parties activate a deal and an independent visitor clicks
    Then the deal is labelled shared-address and its payout stays held
