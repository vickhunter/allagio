---
name: allagio-revenue
version: "0.3.0"
description: Find one relevant SaaS or devtool sponsor for an existing developer tutorial and prepare an owner-approved, disclosed placement over the hosted Allagio MCP connection.
---

# Allagio publisher revenue (`v0.3.0`)

Use the hosted Allagio MCP connection (`allagio`) at `https://allagio.dev/mcp`. Keep the owner's existing agent, editor, and publishing tools. Nothing publishes and no money moves without explicit human approval.

## Workflow

1. **Preview or discover offers.** Start in test mode with `preview_revenue` (writes nothing, works with a keyless bearer token) or call `find_opportunities` with a connected publisher site key and the tutorial's actual body text (10–12,000 characters). Accept `no_match` when fit is weak — commission never compensates for an irrelevant recommendation.
2. **Draft one disclosed placement.** Pick at most one relevant offer per article. Keep placement copy at most 140 characters, stick strictly to claims present in the offer data, and include a clear sponsorship disclosure plus `rel="nofollow sponsored"` on the tracked link.
3. **Pause for human approval.** Show the owner the exact copy, disclosure, destination URL, commission terms, attribution window, refund hold, and payout terms. Call `prepare_placement` with the HTTPS article URL on the publisher's registered domain only after the owner confirms the claims. Never request or handle admin keys, webhook secrets, or encryption keys in chat; `confirm=true` does not authorize publication.
4. **Poll and commit once.** Check `list_agent_tasks` (or `get_placement`) for an approved, unexpired proposal. Call `commit_placement` once (retries return the same receipt) to obtain the tracked link (`/v1/go/<placement_id>`) and approved text. Committing does not publish.
5. **Publish and record the receipt.** Publish the exact approved copy, disclosure, and tracked link through the owner's separately authorized publishing tool (for WordPress, see `docs/recipes/wordpress-tutorial.md`). Any change to copy, surface, or terms requires a new proposal. Then call `record_placement_receipt` with the article URL, published text, and evidence reference (`publisher_reported`, not independent verification).
6. **Track balance and payouts.** Call `get_balance` and `get_payout_history`. Distinguish held, cleared, reserved, maker-reported payment, and publisher-confirmed receipt. An API conversion is not a bank payment; test-mode events are demo evidence only.

## Copyable prompt

Paste this into Claude Code or Cursor after connecting the `allagio` MCP server:

```text
Use the allagio MCP server (skill: allagio-revenue v0.3.0) in test mode on the tutorial below.
1. Call preview_revenue with the tutorial text and return at most one relevant devtool/SaaS sponsor, or no_match if none genuinely fits.
2. If there is a strong match, draft one disclosed placement (<=140 characters, no invented claims) and list the offer's commission, attribution window, and refund hold.
3. Stop and wait for my approval. Do not call prepare_placement, commit_placement, or publish anything.

Tutorial URL: <https://your-site.example/your-tutorial>
Tutorial text:
<paste tutorial text or point to the local file>
```

## Optional `AGENTS.md` snippet

Add this block to a tutorial or content repository's `AGENTS.md` so any coding agent follows the same approval guardrails:

```markdown
## Sponsored placements (Allagio)

- Use the `allagio` MCP server (`https://allagio.dev/mcp`, skill `allagio-revenue` v0.3.0).
- Default to test mode (`preview_revenue`) unless the owner explicitly asks to prepare a live placement.
- At most one sponsor per tutorial; accept `no_match` when relevance is weak.
- Never invent product claims, pricing, or discounts beyond the offer card.
- Every placement must include a clear sponsorship disclosure and `rel="nofollow sponsored"` on the tracked link.
- Never publish, commit a placement, or modify live posts without explicit human approval of the exact copy, link, and terms.
```

## Guardrails and scope

- Use a scoped, expiring publisher key (`ALLAGIO_SITE_KEY`) or an approved OAuth publisher grant for live placement operations. It cannot approve placements, confirm bank receipts, or change owner content settings.
- Owner revocation (`undo_placement`) stops new attribution through the placement link; already accepted clicks remain obligations.
- Verified clients for the hosted MCP server are Claude Code and Cursor (see `docs/mcp.md`). Other clients remain unverified until paste-tested against `https://allagio.dev/mcp`.
