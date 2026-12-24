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

## Verified listings need domain proof

Creating or submitting an offer no longer marks it `verified`. Maker offers start as `unverified`. `run_assessment` (`POST /v1/maker/products/:id/assess`) also looks for the product's token at `/.well-known/offer-rails.txt` or in the home page's `offer-rails-verification` meta tag. Product and assessment responses carry a `verification` object with the exact file URL, file body and meta tag. After proof, offers whose landing page is on the proved host (with or without `www.`) become `verified`, and matching catalog rows can be claimed. Changing the product website clears the proof. The proof is optional: it does not block submitting or matching.

Migration `077_product_domain_proof.sql` adds `products.verification_token` and `products.verified_at` and resets existing `verified` offers to `unverified`, because none of them has a stored proof. The marketplace labels an unproved maker offer "Listed by the maker. Domain not proved yet." instead of calling it public program information.

## Agent first steps and MCP errors

The maker recipe starts at `register_product`; hosted `/mcp` has no `register_maker`. The publisher 403 for a new token names the next call. MCP tool errors now include the ORP error code and message, and every entry of `fix_hints` when a submission is blocked.
