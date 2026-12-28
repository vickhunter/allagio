# Allagio

This file is a pointer. It is not a second copy of the rules.

Full text: [/llms-full.txt]({{PUBLIC_BASE_URL}}/llms-full.txt)

Discovery: POST /v1/agent-tokens with {} and no key. POST /mcp with Authorization: Bearer. The configured origin is {{PUBLIC_BASE_URL}}. A2A task transport is JSON-RPC at /a2a: a tasks/send data part carries an ORP envelope. ORP, works over MCP.

## Connect a hosted assistant

POST /v1/agent-tokens with {}.
Send the access_token as Authorization: Bearer to /mcp.
The bearer is not an X-API-Key or X-Admin-Key.
POST /orp/join with {}.
Read tools/list on /mcp.
No sign-in link.
Read capabilities.checks.claims in GET /.well-known/orp.json. With placement_publish set to auto, prepare commits only when the domain is verified and claim checks are live (real).
New sites ask a person before anything is published. Automatic publishing also waits until the domain is verified and automatic checks are available. You choose how decisions work: Ask me every time, Approve within my rules, or Approve anything that passes the checks. Until those checks are available, each of the last two still waits for a person. An agent can only tighten these rules; loosening them requires you.
On an ORP 0.4 deal, GET /orp/deals/{deal} returns approved_by.
Each entry has step, party, and agent or owner.
A 0.3 deal does not include approved_by.
When that read fails, an ORP 0.4 deal stays HTTP 200 and sets approvals_unavailable to true.
approved_by is omitted.
A 0.3 deal does not include approvals_unavailable.
The deal steps are in /llms-full.txt.
