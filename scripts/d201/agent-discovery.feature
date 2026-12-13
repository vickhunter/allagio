Feature: home response points agents to the docs

  # Run from affilio-api: go test ./internal/handlers -run '^TestD201AgentFindsDocsFromHome$' -count=1 -v

  Scenario: agent given only the URL finds the docs from /
    Given a local test-mode host
    When the agent fetches only the given URL as HTML
    Then the HTML exposes the free-value paragraph without JavaScript
    And the agent finds and follows both docs links from the response
    And both docs open with the same free-value paragraph
