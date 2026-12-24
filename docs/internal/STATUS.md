# Status

Add a dated note at the top for each behavior change.

## Verified listings need domain proof

Creating or submitting an offer no longer marks it `verified`. Maker offers start as `unverified`. `run_assessment` (`POST /v1/maker/products/:id/assess`) also looks for the product's token at `/.well-known/offer-rails.txt` or in the home page's `offer-rails-verification` meta tag. Product and assessment responses carry a `verification` object with the exact file URL, file body and meta tag. After proof, offers whose landing page is on the proved host (with or without `www.`) become `verified`, and matching catalog rows can be claimed. Changing the product website clears the proof. The proof is optional: it does not block submitting or matching.

Migration `077_product_domain_proof.sql` adds `products.verification_token` and `products.verified_at` and resets existing `verified` offers to `unverified`, because none of them has a stored proof. The marketplace labels an unproved maker offer "Listed by the maker. Domain not proved yet." instead of calling it public program information.

## Agent first steps and MCP errors

The maker recipe starts at `register_product`; hosted `/mcp` has no `register_maker`. The publisher 403 for a new token names the next call. MCP tool errors now include the ORP error code and message, and every entry of `fix_hints` when a submission is blocked.
