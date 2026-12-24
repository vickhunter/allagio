# Status

Add a dated note at the top for each behavior change.

## 2026-12-24: planned trades page

- `/trade` shows how trading a mention will go: what each side gives, how both know it happened, and what an owner can do when the other side forgets. It is marked as planned. Nothing on it starts a trade.
- The home page and `/start` link to it.

## 2026-12-24: your deals, one deal and permissions in the Overnight design

- `/owner/deals`, `/owner/deals/{id}` and `/owner/permissions` are one built page (`ui/landing/src/owner`), served by `OwnerApp` with the owner's CSRF token. They replace the deals list in `workspace.js`.
- Your deals shows what moved in the last day, what needs an answer, what is under way, and every deal. One deal shows both sides' promises and, by state, the answer, the history, the proof or what is missing.
- `GET /owner/api/deals` adds `side` and `pay`. `GET /owner/api/deals/{id}` adds `terms_hash`, the state of each obligation, and `result` on events. An answer is sent with the hash of the terms on screen.
- Permissions, "Ask for a change" and "No, thanks" use `/owner/api/permissions` and `/owner/api/approvals`. Where those are missing, the page links to the settings and a deal can only be approved.
- Matches, undo and spending this month have no data source yet, so they are not shown. Trades say "Planned".
- The other account pages keep their content and take the new colours and type. Sign-in can now return to the deals and permissions pages.

## 2026-12-24: live deals page and start steps

- `/live` lists the deals from `GET /v1/deals/recent` by kind and stage, with a filter by stage. With no deals it shows a set labelled simulated.
- `/start` asks for a goal, an address and limits, and turns them into one line for the agent. Nothing is stored or sent. The line asks the agent to keep to the limits; the approval settings in the dashboard are what Allagio enforces.
- "Trade a mention" can be picked and says it is not built yet.
- "Connect your agent" now opens `/start`. The manual setup stays at `/agents`.

## 2026-12-24: marketplace in the Overnight design

- `/marketplace` and `/marketplace/:id` use the same header, footer and boats as the home page. Search, category, trust filter, load more, claim, apply and the agent call are unchanged.
- "I need customers" opens the publisher directory at `/publishers/#directory`, because the marketplace lists maker offers only.

## 2026-12-24: new home page

- `/` shows the "Overnight" design: one example deal told from evening to payment, with real deals from `GET /v1/deals/recent` when there are any and labelled simulated ones when there are none.
- The new page is in English only. The other pages keep their five languages.
- `home.md` is now generated from the no-JavaScript home page by `ui/landing/scripts/stamp-hosted.mjs`, so the two can no longer differ.
- The post preview stays at `/try`. The home page no longer repeats it.
- Marked as planned on the page: the four-row permission table, trading a spot in an app for a mention, and moving a deal to another agent.
- The share image is made from `ui/landing/scripts/social-preview.html`.

## Verified listings need domain proof

Creating or submitting an offer no longer marks it `verified`. Maker offers start as `unverified`. `run_assessment` (`POST /v1/maker/products/:id/assess`) also looks for the product's token at `/.well-known/offer-rails.txt` or in the home page's `offer-rails-verification` meta tag. Product and assessment responses carry a `verification` object with the exact file URL, file body and meta tag. After proof, offers whose landing page is on the proved host (with or without `www.`) become `verified`, and matching catalog rows can be claimed. Changing the product website clears the proof. The proof is optional: it does not block submitting or matching.

Migration `077_product_domain_proof.sql` adds `products.verification_token` and `products.verified_at` and resets existing `verified` offers to `unverified`, because none of them has a stored proof. The marketplace labels an unproved maker offer "Listed by the maker. Domain not proved yet." instead of calling it public program information.

## Agent first steps and MCP errors

The maker recipe starts at `register_product`; hosted `/mcp` has no `register_maker`. The publisher 403 for a new token names the next call. MCP tool errors now include the ORP error code and message, and every entry of `fix_hints` when a submission is blocked.
