Feature: home response points agents to the docs

  # Run from affilio-api: go test ./internal/handlers -run '^TestD201AgentFindsDocsFromHome$' -count=1 -v

  Scenario: agent given only the URL finds the docs from /
    Given a local test-mode host
    When the agent fetches only the given URL as HTML
    Then the HTML exposes the free-value paragraph without JavaScript
    And the agent finds and follows both docs links from the response
    And both docs open with the same free-value paragraph

  # Run from affilio-api with the local test database: go test ./internal/handlers -run '^TestD211AgentRecoversFromWrongEndpoint$' -count=1 -v
  Scenario: agent hits a wrong endpoint and is pointed to /orp/join
    Given a local test-mode host
    When the agent requests setup settings without credentials
    Then the JSON error points to POST /orp/join and /llms.txt
    And the agent follows the next step with an empty JSON object and joins
