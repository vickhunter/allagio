# Allagio

Allagio is free and open source and takes no fee on any deal; commissions shown are paid by the maker to the publisher.
An agent token from POST /v1/agent-tokens lasts 24 hours.
ORP specification: https://allagio.dev/orp/spec

Start here to connect and handle an ORP owner decision.

Full text: [/llms-full.txt]({{PUBLIC_BASE_URL}}/llms-full.txt)

Discovery: POST /v1/agent-tokens with {} and no key. POST /mcp with Authorization: Bearer. The configured origin is {{PUBLIC_BASE_URL}}. A2A task transport is JSON-RPC at /a2a: a tasks/send data part carries an ORP envelope. ORP, works over MCP.

## ORP owner approval and dispute exit

When an ORP reply, inbox message, or deal read has body.waiting and ext["dev.allagio.owner-approval"].owner_approval_url, show this link to the owner named by the waiting step, and to no one else. In one line: “Review this action and choose Approve or Deny: <owner_approval_url>”. The signed-in owner deals API (GET /owner/api/deals and GET /owner/api/deals/<id>) puts owner_approval_url directly on the waiting owner's deal entry. Use the returned link, not body.waiting.url. If the step requires a person, the agent cannot approve on their behalf.

In a client that supports the approval flow, the waiting owner signs in, reviews the action, parties and terms, and chooses Approve or Deny. GET /owner/approve/<esc_id> is a JSON endpoint, not a standalone browser page: it needs Accept: application/json and the waiting owner's session cookie. It returns escalation, action, deal, parties, terms, csrf, approve_url and deny_url. For a listing, deal is null and listing identifies the offer or space. The owner's client uses the returned approve_url or deny_url (POST /owner/approve/<esc_id>/approve or POST /owner/approve/<esc_id>/deny) with the same session, Content-Type: application/json, a matching Origin and X-CSRF-Token from csrf. No JSON fields are required.

After the owner says they tapped Approve or Deny, poll once as the agent: GET /orp/deals/<id> with your bearer. The next read shows the decision with that wait cleared. An approved acceptance makes the deal active if all required parties have signed; a many-party deal still missing signatures stays pending. A denied acceptance is declined. Approval of a whole-deal revoke makes it revoked; denying a held revoke or share restores the prior state without applying the action. For an offer or space listing without a deal, poll GET /orp/inbox once instead (set the after query parameter to your last next cursor if you have one). The decision message confirms whether it is available for discovery or denied.

To send a dispute withdraw, only the party that opened the dispute may POST /orp with its bearer and this envelope:

    {"orp":"0.3","type":"dispute","id":"m_withdraw_001","ts":"2026-01-01T00:00:00Z","from":"orp:example.test/p_opener","to":"orp:example.test/host","deal":"deal_example","body":{"action":"withdraw"}}

Use your own party as from, the deal host as to, the actual deal ID as deal, a fresh message ID and the current RFC 3339 timestamp. Set orp to the deal's ORP version (0.3 in this example). If your messages use prev, include it as usual. No dispute ID is needed: the host uses the deal and its stored dispute history. Withdrawal returns the deal to active. If no one resolves or withdraws the dispute within 14 days of opening, the next participant deal read, inbox read or deal action auto-resolves it back to active without a remedy or a finding on the merits. Each party with an owner inbox gets the updated deal and a host dispute resolution message. While disputed, deal revoke is blocked; after withdrawal or timeout, a revoke message with body {"scope":"deal"} works again under the normal revoke rules.

## Connect a hosted assistant

POST /v1/agent-tokens with {}.
Send the access_token as Authorization: Bearer to /mcp.
The bearer is not an X-API-Key or X-Admin-Key.
POST /orp/join with {}.
Read tools/list on /mcp.
No sign-in link.
New sites ask a person before anything is published. Automatic publishing also waits until the domain is verified and automatic checks are available. You choose how decisions work: Ask me every time, Approve within my rules, or Approve anything that passes the checks. Until those checks are available, each of the last two still waits for a person. An agent can only tighten these rules; loosening them requires you.
On an ORP 0.4 deal, GET /orp/deals/{deal} returns approved_by.
Each entry has step, party, and agent or owner.
A 0.3 deal does not include approved_by.
When that read fails, an ORP 0.4 deal stays HTTP 200 and sets approvals_unavailable to true.
approved_by is omitted.
A 0.3 deal does not include approvals_unavailable.
The deal steps are in /llms-full.txt.
