Feature: One-line agent setup (D-194)
  A developer connects an agent by pasting one line in a fresh shell.
  The line uses that client's documented MCP add.
  The bearer comes from POST /v1/agent-tokens with an empty object.
  There is no separate token export and no hand-edited JSON.

  Scenario: agent connects in one line
    Given a local Allagio server
    And a fresh shell with no client config
    And Cursor already has another MCP server configured
    When I paste the Claude Code connect line
    Then I see the MCP tool list
    When I paste the Claude Code connect line again
    Then I see the MCP tool list
    When I list Claude tools in a later session from another directory
    Then I see the MCP tool list
    When I paste the Cursor CLI connect line
    Then I see the MCP tool list
    And the other MCP server is still configured
    When I list Cursor tools in a later session
    Then I see the MCP tool list
    When I paste the Cursor CLI connect line again
    Then I see the MCP tool list
    And the other MCP server is still configured
    When I paste the Cursor CLI connect line over invalid JSON
    Then the invalid Cursor config is left unchanged
