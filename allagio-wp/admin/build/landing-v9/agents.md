Allagio · MCP server

Connect your agent to the Allagio MCP server to find offers and prepare a placement for review.
Connect your agent to Allagio.
Works with Claude Code, Cursor CLI, and MCP-compatible agents.
1. Create a 24-hour agent token.
2. Add the server to your MCP client.
Using a desktop client? Restart it after the export so it can read ALLAGIO_TOKEN, or paste the token value in place of ${env:ALLAGIO_TOKEN}.
Give your agent this line to start
Join with POST /v1/agent-tokens and send the bearer.
POST /v1/agent-tokens with {}.
Send the access_token as Authorization: Bearer to /mcp.
POST /orp/join with {}.
Read tools/list on /mcp.
No sign-in link.
llms.txt
Makers
Publishers
Protocol
Agents
Use cases
Privacy
Terms
