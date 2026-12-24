# Status

Add a dated note at the top for each behavior change.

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
