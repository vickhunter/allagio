# Status

Add a dated note at the top for each behavior change.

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
