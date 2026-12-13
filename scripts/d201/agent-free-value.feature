Feature: agent given only the URL explains the free value in its first message

  # Run: cd affilio-api && make test-db-up && AFFILIO_TEST_DATABASE_URL=postgresql://affilio:password@localhost:5433/affilio_test go test ./internal/handlers -run '^TestD201AgentGivenOnlyTheURL$' -count=1 -v

  Scenario: the docs open with what each side gets free
    Given a local test-mode host
    When the agent reads /llms.txt and /skill.md
    Then both open with the free-value paragraph for a publisher and a maker
    And that paragraph has no numbers

  Scenario: the do-this-now block runs
    Given a local test-mode host
    When the agent reads the do-this-now block in /llms.txt and /skill.md
    Then the block is at most 15 lines in both docs
    And each call in the block returns the 2xx status the block names

  Scenario: an agent-only join needs no email
    Given a local test-mode host
    When the agent joins with an empty body and no email
    Then it gets a token and a party
    And the token works on /orp/monetize

  Scenario: signup for a domain reads categories from its homepage
    Given a local test-mode host
    And the homepage of victormotricala.it is the saved fixture
    When a publisher signs up with only that domain
    Then the signup returns categories including ai-engineer and agenti-ai
    And categories_source is page_unverified
