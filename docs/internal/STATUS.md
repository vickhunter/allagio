# Status

Add a dated note at the top for each behavior change.

## D-234 · A2UI 1.0 placement cards

WordPress checks the article for an existing commission disclosure before appending the Sponsored card, so card text cannot suppress the approved notice.

For pending, unexpired placements, hosted review shows the selected confirmation form. Decline uses the existing owner revocation action. The fallback review link shows both choices. Only a signed-in owner's CSRF-protected POST changes the placement.

WordPress renders an optional committed Sponsored surface as a native Gutenberg HTML block. It retains the site-local tracking proxy, approved copy, disclosure, receipt and removal/restore flow. Missing or invalid surfaces use the existing paragraph. The [card contract](../../design/offer-rails.md) defines the supported message and frozen component lists. The current placement API supplies legacy data, so native rendering requires a producer to include the surface.

The [React reference preview](../../packages/a2ui-preview/) shows sample owner and reader cards in light and dark themes. Approve and Decline open hosted owner review with a decision intent. The owner must confirm there. Run `npm ci && npm test && npm run build` in `packages/a2ui-preview`, then open `index.html` locally. `npm run fixture` regenerates the standalone WordPress article with PHP. `npx playwright install chromium && npm run proof` checks both widths.
