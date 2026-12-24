# Status

Add a dated note at the top for each behavior change.

## D-237 — MCP directory readiness

Hosted `/mcp` accepts browser requests from `https://claude.ai` and `https://chatgpt.com` with the usual bearer authentication. Preflight and transport responses allow `Mcp-Session-Id` and `MCP-Protocol-Version` alongside the existing request headers and expose `Mcp-Session-Id`. The extra origins apply only to `/mcp`.

`GET /support` serves a public HTML page linking to GitHub Issues and `/docs`. The registry document and MCP server card now describe Allagio as a free, open-source MCP server for AI agents to find and negotiate sponsorship offers.
