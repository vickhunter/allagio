# Status

Add a dated note at the top for each behavior change.

## 2026-12-24: deal permissions

- `list`, `propose`, `counter` and `accept` are separate steps next to the existing ones. Limits per deal and per month, "always ask above" and a lowest price are new. An owner sets them in general or for one agent, and can pause every agent.
- An ask is always answered by a signed-in owner. Agent bearers no longer approve on `POST /orp/approve/{escalation}`, and `activate` no longer answers an ask. A deal needs both parties claimed.
- The checks hold for both sides, so a deal proposed by the payer's agent waits for the payer when its choices or limits say so.
- New owner endpoints, for the permissions and approvals screens:
  - `GET|PUT /owner/api/permissions`, `PUT /owner/api/permissions/paused`
  - `GET|PUT /owner/api/agents/:id/permissions`
  - `GET /owner/api/approvals`, `POST /owner/api/approvals/:id/approve|decline|change`
- An offer opens only the number of deals its `limit` names, and an expired offer opens none.
- A message for another host leaves only when the agent may send it alone. Payments and accepts to another host are refused.
- Migration `078_deal_permissions.sql` runs before the new binary. Existing rows copy `placement_publish` into `list` and start with `accept` on `ask`, so owners who let agents commit alone choose that again.
- Open: asks for site signup, matching, publishing through `/v1/placements`, link changes and payouts still wait in the operator queue, not in the owner's approvals list. A new site still starts `link_change` on `auto`. A connected (OAuth) agent cannot call `/orp`, so only a joined agent with a live token negotiates.

## D-234 · A2UI 1.0 placement cards

WordPress checks the article for an existing commission disclosure before appending the Sponsored card, so card text cannot suppress the approved notice.

For pending, unexpired placements, hosted review shows the selected confirmation form. Decline uses the existing owner revocation action. The fallback review link shows both choices. Only a signed-in owner's CSRF-protected POST changes the placement.

WordPress renders an optional committed Sponsored surface as a native Gutenberg HTML block. It retains the site-local tracking proxy, approved copy, disclosure, receipt and removal/restore flow. Missing or invalid surfaces use the existing paragraph. The [card contract](../../design/offer-rails.md) defines the supported message and frozen component lists. The current placement API supplies legacy data, so native rendering requires a producer to include the surface.

The [React reference preview](../../packages/a2ui-preview/) shows sample owner and reader cards in light and dark themes. Approve and Decline open hosted owner review with a decision intent. The owner must confirm there. Run `npm ci && npm test && npm run build` in `packages/a2ui-preview`, then open `index.html` locally. `npm run fixture` regenerates the standalone WordPress article with PHP. `npx playwright install chromium && npm run proof` checks both widths.

## D-237 — MCP directory readiness

Hosted `/mcp` accepts browser requests from `https://claude.ai` and `https://chatgpt.com` with the usual bearer authentication. Preflight and transport responses allow `Mcp-Session-Id` and `MCP-Protocol-Version` alongside the existing request headers and expose `Mcp-Session-Id`. The extra origins apply only to `/mcp`.

`GET /support` serves a public HTML page linking to GitHub Issues and `/docs`. The registry document and MCP server card now describe Allagio as a free, open-source MCP server for AI agents to find and negotiate sponsorship offers.

## User program validation (D-208)

`POST /v1/user-programs` requires a nonblank `name` (up to 255 characters) and a valid `domain` unique to the site. Pasted HTTP(S) URLs contribute only the host and optional port. Internationalized domains use their ASCII DNS form. The optional `affiliate_link` may be blank or an HTTP(S) URL up to 512 characters. Invalid requests return HTTP 400 with `error` and `field`. The field is `body` for malformed JSON, a non-object payload or a request over 32 KiB.

## Verified listings need domain proof

Creating or submitting an offer no longer marks it `verified`. Maker offers start as `unverified`. `run_assessment` (`POST /v1/maker/products/:id/assess`) also looks for the product's token at `/.well-known/offer-rails.txt` or in the home page's `offer-rails-verification` meta tag. Product and assessment responses carry a `verification` object with the exact file URL, file body and meta tag. After proof, offers whose landing page is on the proved host (with or without `www.`) become `verified`, and matching catalog rows can be claimed. Changing the product website clears the proof. The proof is optional: it does not block submitting or matching.

Migration `077_product_domain_proof.sql` adds `products.verification_token` and `products.verified_at` and resets existing `verified` offers to `unverified`, because none of them has a stored proof. The marketplace labels an unproved maker offer "Listed by the maker. Domain not proved yet." instead of calling it public program information.

## Agent first steps and MCP errors

The maker recipe starts at `register_product`; hosted `/mcp` has no `register_maker`. The publisher 403 for a new token names the next call. MCP tool errors now include the ORP error code and message, and every entry of `fix_hints` when a submission is blocked.
