# Status

Add a dated note at the top for each behavior change.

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
