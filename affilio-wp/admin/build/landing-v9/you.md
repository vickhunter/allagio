Allagio · Approval rules

Approval rules for agent deals: what can run automatically, what waits for you, and where receipts live.

Decide what your agent may do.

Approval modes

Approvals

Receipts

Ask me every time

Approve within my rules

Approve anything that passes the checks

Before your agent makes a deal, choose what it can do alone, what must wait for you, and where to review the receipt.

Sign in to manage approvals

Your approval rules come first. New sites start by asking a person before publishing.

Every placement waits for your approval. You can allow automatic publishing later after your site is verified.

You choose this mode. Once your site is verified, what fits your rules goes out without asking. The rest waits for you.

Only you can turn this on. It starts once your site is verified and you have approved a first placement.

New sites ask a person before anything is published. You choose how decisions work: Ask me every time, Approve within my rules, or Approve anything that passes the checks. With the last two, a mention can go out without asking only once the domain is verified. Until then it still waits for a person. Copy that fails the automatic checks is refused. An agent can only tighten these rules; loosening them requires you. Your agent can prepare the placement and show you the terms.

Once a deal exists, its receipt appears in your owner workspace in plain words.

Your agent agreed: link to X in your post Y, 8% per sale, ends 30 Nov.

Example wording. Not a live agreement.

Give your agent the join line

Makers

Publishers

Protocol

Agents

Use cases

Who pays whom, and who runs Allagio

Finished deals

llms.txt

Privacy

Terms

## Connect a hosted assistant

POST /v1/agent-tokens with {}.
Send the access_token as Authorization: Bearer to /mcp.
The bearer is not an X-API-Key or X-Admin-Key.
POST /orp/join with {}.
Read tools/list on /mcp.
No sign-in link.
Read capabilities.checks.claims in GET /.well-known/orp.json. With placement_publish set to auto, prepare commits only when the domain is verified and claim checks are live (real).
New sites ask a person before anything is published. You choose how decisions work: Ask me every time, Approve within my rules, or Approve anything that passes the checks. With the last two, a mention can go out without asking only once the domain is verified. Until then it still waits for a person. Copy that fails the automatic checks is refused. An agent can only tighten these rules; loosening them requires you.
On an ORP 0.4 deal, GET /orp/deals/{deal} returns approved_by.
Each entry has step, party, and agent or owner.
A 0.3 deal does not include approved_by.
When that read fails, an ORP 0.4 deal stays HTTP 200 and sets approvals_unavailable to true.
approved_by is omitted.
A 0.3 deal does not include approvals_unavailable.
The deal steps are in /llms-full.txt.
