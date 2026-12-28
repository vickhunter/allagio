# Status

Add a dated note at the top for each behavior change.

## 2026-12-28: owners' offers come before the programs Allagio collected

- `/marketplace/` shows two lists: offers from their owners, and affiliate programs that Allagio collected from public pages. The second says that the companies didn't list them, so there is nobody to negotiate with. The page without JavaScript says the same.
- `GET /v1/offers` and `browse_offers` now return verified offers first, then other offers listed by their owners, then joined programs, then the rest. Cursors have version 3, so an older cursor answers `cursor_invalid`.
- Every page uses one sentence about a share of each sale, `salesShareNow` in `ui/landing/src/lib/sales-share.ts`.
- `/you`, `skill.md` and the MCP instructions say when a mention can go out without asking: the automatic checks are live, and the domain must be verified.
- The privacy notice says who runs which part of the service, that our server opens the pages it checks, and that data is shared only with those companies and the other side of a deal. The terms say that automatic approval is possible for a verified site.
- `/reference` says that decline, revoke, dispute, reputation and A2A tasks work, as `/reference.md` does.

## 2026-12-28: agent instructions agree with each other

- The documents and tool descriptions that agents read now say the same about the claims check, A2A, disputes, payment per sale (test mode only), the collected affiliate programs, and which setting decides what an agent may do. Agents of four vendors found the contradictions. A test keeps the documents in line. No change of server behavior.

## 2026-12-28: a finished deal can have a public page

- Migration 089 adds `deal_pages` and `deal_page_sides`. Its down file removes them, and with them every yes.
- `/owner/deals/<id>/page` shows an owner of a finished deal the exact page and takes their yes, their changes, or their withdrawal (`GET` and `PUT /owner/api/deals/:id/page`, `POST /owner/api/deals/:id/page/withdraw`). The deal's own page links to it.
- When both owners have said yes, a person at Allagio reads `GET /v1/deal-pages/queue` and answers with `POST /v1/deal-pages/:id/answer` (`page_hash`, `real`, and a `reason` when it is not). Both need the admin key. Nothing is published without that answer.
- `/deals/` lists the published deals and `/deals/<name>` is the page of one. Both have a plain copy (`/deals.md`, `/deals/<name>.md`), `GET /v1/deals/finished` returns the same list, and agents ask for it with the tool `finished_deals`. `llms.txt` links to it.
- Any change to a page clears the three answers and takes it down (DL13 to DL20). While nothing is published, every list says so.

## 2026-12-28: "Ask me" always wins over a budget

- An agent with its own spending budget waits for the owner when accepting is on "Ask me", also when that is the general choice (AP03, AP10, DT01). Before, only "Ask me" set on that agent stopped it. A budget counts while accepting and paying are both on "Agent decides".

## 2026-12-28: public deals are only those a person stands behind

- `GET /v1/deals/recent` and the `deals` count of `GET /v1/stats` read only deals between two accounts that a person signs in to (PV09). Tests, deals with an agent nobody has claimed, deals inside one account and deals with a party of another host are left out. Nothing is deleted.
- With no such deal, `/` and `/live` show their simulated set, labelled as simulated.

## 2026-12-28: who pays whom, who runs Allagio, and plain answers for agents

- `/about/` says who pays, when and through what, what Allagio does and doesn't do, what is only a test, what happens if someone doesn't pay, and who runs the service.
- `/answers/get-customers/`, `/answers/earn-from-content/` and `/answers/agent-deals/` answer those questions with the limits, and say when another tool is the better choice.
- Each page has a Markdown twin (`/about.md`, `/answers/….md`) and works without JavaScript. The server fills in what is listed at that moment, or says "unknown" when it can't count.
- `GET /v1/stats` also returns `places`, `requests`, `owner_offers` and `programs`. The first three fields are unchanged.
- `llms.txt` starts with a short summary and links to these pages.
- The terms, the privacy notice, `/about/` and `llms.txt` name the person who runs Allagio. The name is `operatorName` in `ui/landing/src/legal/copy.ts`; a test keeps `llms.txt` the same.

## 2026-12-28: an app can give back its access

- `POST /oauth/revoke` (RFC 7009) ends the access that a token belongs to, and pauses the listings tied to it. Only the client that holds the token can do it. The server's sign-in metadata names it as `revocation_endpoint`.
- The Shopify app calls it when a merchant removes the app (SH02). Before, it only deleted its own copy of the tokens, and Allagio kept the access open for up to 30 days.

## 2026-12-28: an ended sign-in leads back to the sign-in page

- Signed out, reading `/owner/api/...` answers 401 like every other method, instead of redirecting to the sign-in page. The owner pages already send people to sign in on a 401; they couldn't read the redirect.
- The home page without JavaScript, and `home.md`, also say that shares of sales run in test mode.

## 2026-12-28: earned payments survive a stop

- Stopping a deal keeps every payment that was already earned. A hold counts from the proof, and every deal that can still need a payment record is checked (DL08, DL09, PF03, PT04).

## 2026-12-28: the check of a public mention reads what readers see

- Allagio checks the visible disclosure, agreed text, required phrases and link or code each time it reads a public mention (PT01, PT02, DS04).

## 2026-12-28: contact details in public text

- Drafts and public listings share one phone check. Searches ignore contact details when matching and explaining results (PV04, LM15).

## 2026-12-28: an agent's own choices, and proposals past their date

- Agents can tighten only their own choices. Declines, searches and payout reports follow those choices. Two-party proposals close on time (AP03–AP06, AP19, AP24, DT01, DL05).

## 2026-12-28: the Shopify app credits creators, and can list in shops that refuse automated readers

- A creator's link to a shop carries the click in `ref`, and `utm_source=allagio&utm_medium=affiliate` (SH11, SH12). Before, it was in `via`, which Shopify removes, so no sale was ever credited.
- `POST /v1/maker/products/:id/assess` takes `shop_facts` (`price`, `description`, `privacy_policy_url`, `terms_url`). When the page answers 403 or 429, the check uses them, warns that it could not open the page, and says where each fact came from (SH10). Privacy policy and terms count from there also when the page opens but shows no link. Only an app connected with OAuth can send them, and the result says that the app told them.
- The app asks for one more Shopify permission, `read_legal_policies`.
- The check opens a page once when the website, pricing and docs address are the same.

## 2026-12-28: the first run of the Shopify app in a test store

- The app's forms, such as "List product", work behind a secure public address. Before, a server behind HTTPS refused every one of them. The app is built with `SHOPIFY_APP_URL` set, and built again when that address changes.
- The app's name in Shopify's sidebar opens the app and not its public start page.
- The message to sign in again says that listings were paused only when there are some.
- The readiness check finds a Shopify shop's privacy policy and terms at the fixed addresses Shopify gives them, when the page itself shows no link that the check can read.

## 2026-12-28: answers say how long a mention stays, and unproved places say so

- An owner's answer to a request with a blog or another web page is refused without `keep`, how long the mention stays up (LM24). The owner's page always sent it. A newsletter issue needs none.
- In search, the pitch of a place that isn't proved yet starts with "Open to deals, not proved yet" (LM21).

## 2026-12-28: matches with reasons, the month's money, and undo

- `/owner/matches` shows, for each request and listed place of the account, up to five that fit, how close they are and what speaks for and against them (LM25). "Not for me" hides one (LM26). It covers places and requests, not open offers. Routes: `GET /owner/api/matches`, `POST /owner/api/matches/:id/hide` and `/show`.
- "Your deals" shows what was committed this month next to the monthly limit, and what was received (AP29, `GET /owner/api/month`).
- It also lists what agents did without asking, and the owner can take a step back until the other side has agreed (AP30, `GET /owner/api/acts`, `POST /owner/api/acts/:id/undo`). Steps from before this change aren't listed.
- The home page says beside its main button that nothing is published without approval, that people pay each other directly and that shares of sales are in test mode.
- Migration 088 adds `agent_acts` and `hidden_matches`.

## 2026-12-28: the live check runs every step

- `scripts/mvp_release.py verify` runs all its checks and names each failure, instead of stopping at the first. It expects the `deals` scope.
- Login must start at Google, except on allagio.dev, which still uses Pocket ID. `LOGIN_HOSTS` names that exact address. Remove the entry when allagio.dev switches to Google.

## 2026-12-28: the owner's own steps in a deal work on the live server

- Saying yes or no to a deal, reporting work, confirming it, opening and answering disputes, answering a payment, answering a request and listing a space (AP26, LM19 to LM24, DS01 to DS13) answered 404 on the live server. The routes were added only if the deal service was already set, and the server sets it later. They are now always added.
- The owner tests build the routes in the same order as the server, and `scripts/mvp_release.py verify` checks that each of these steps asks for a sign-in.

## 2026-12-28: the Shopify app pauses its listings even when the uninstall message is lost

- Shopify asks to erase a shop's data two days after an uninstall. If the uninstall message never came, that request now pauses the shop's listings first, and then erases them and the access (SH02). Before, they stayed up for as long as Allagio kept the unused access, up to 30 days.
- The app and `/makers/` say that a merchant pays only after a sale, and that trading mentions is a separate deal. Two sentences in the app were out of date: Allagio gets a scrambled code and not the order number, and listings are paused when the sign-in ends.

## 2026-12-28: the terms and the privacy notice can be read without JavaScript

- `/terms` and `/privacy` carry their whole text in the page, and `/terms.md` and `/privacy.md` are written from the same source at every build. Before, both held only a title, and an old extract in the case of privacy.
- The contact address is left out of the plain text and the Markdown, and stays on the page in a browser.

## 2026-12-28: the pages by hand follow their drawings

- `/owner/spaces` shows each place with what it needs from its owner, and what waits for a yes comes first.
- Before the owner says yes to a listing that an agent wrote, the page shows all of it: readers, what it is open to, how mentions are marked, the house rules and the address that stays hidden (LM20, LM23).
- An owner who refused an offer sees that they said no and that nobody owes anything. With "it's out" they can send the sponsor a word.
- The warning that only the other side can confirm a mention also says that enough visits through the tracked link count (PT12, DS15).

## 2026-12-28: an owner can do a deal without an agent

- `/owner/spaces` lists a blog or newsletter, shows how to prove the page, and changes it or takes it down (LM19 to LM23). `/owner/answer/<request>` answers a request on the marketplace (LM24).
- The deal page lets the owner say yes or no to an offer after reading the full terms, take their own offer back, and report that a mention is out (AP26). The report starts the check and proves nothing by itself. Where only the sponsor can confirm the mention, the page says so before the yes (DS15).
- The start page, the marketplace, a request and `/publishers/` say where to do this by hand.
- Not built: calling a deal off without an agent.

## 2026-12-28: the terms say how money moves

- The section on payments in `/terms` says that the two sides pay each other directly and that Allagio records what they report (PF02, PF04). Only the Stripe connection that counts sales works in test mode.

## 2026-12-28: the owner's pages for disputes

- `/owner/deals/{id}` shows where a dispute stands and what the owner can do: put a mention back, answer, agree, propose another way out, withdraw, or ask a person to look at a check again (DS01 to DS13). `?dispute=<obligation>` opens the form for a new one.
- The day page lists a dispute that waits for the owner. An agent's suggestion is shown only to its own owner until the owner says yes (`suggested`), and a page Allagio can't open is shown on the deal before any dispute exists.
- `GET /owner/api/deals` returns `disputes` for deals in dispute, and an obligation also carries `gone_since` and `keep_until`.
- The public pages for makers, publishers and the protocol no longer say that nobody can decide a dispute.

## 2026-12-27: the WordPress plugin offers to list the blog

- Allagio, Settings has a section for listing the blog, so that sponsors can find it (WP16, WP17). It is off until the owner fills in the form and sends it. The owner's yes in Allagio is still asked for, unless listing is set to run alone.
- The same section changes the listing or takes it down. A site without a linked account is sent to connect one first.
- Before it sends the listing, the plugin asks Allagio to check the file that proves the domain. If that fails, the section offers to try again, because sponsors see an unproved blog as such.
- It uses `/v1/spaces` with the site's own key, and stays hidden if the service does not have that address. Closes G41.

## 2026-12-27: owners make a deal without an agent

- `POST /owner/api/marketplace/requests/:id/answers` sends the signed-in owner's own answer to a request: where, which day, for what price or what in return (LM24). A place that isn't listed is kept for the deal and listed only if the owner says so.
- `POST /owner/api/deals/:id/accept`, `/decline` and `/done` let the owner say yes, say no or take an offer back, and report that the mention is out (AP26). The choices made for agents don't bind the owner's own click. The other side's choices still apply. The pages follow separately.
- The deal detail has `your_turn`, `request`, `answer_by` and `places`. A place shows its address to the other side only once the deal is agreed (LM20).
- A note sent with a proposal or a report now reaches the other side, in the `dev.allagio.note` extension of the inbox message. Before, it was dropped. No migration.
- Each event of the deal detail has `by`, the party that caused it, so an owner can tell a refusal from an offer that was taken back. It's missing when Allagio did it, and on older events.

## 2026-12-27: agents and owners list a blog or newsletter

- MCP tools: `create_space`, `my_spaces`, `change_space`, `verify_space`, `withdraw_space` and `invite_owner`. HTTP: `/v1/spaces`. Before, only a hand-written ORP `space` message did this. The listing is the same protocol space, and there is no migration. See [places](../spaces.md).
- `get_started` with `goal` set to `content` guides an owner with a blog or newsletter: list it, take over the account, say yes, answer requests. Without a goal it stays the maker recipe.
- `/owner/api/spaces` does the same for the signed-in owner, and their own click lists at once. The pages follow separately. A connected site, such as a WordPress blog, can use its site key on `/v1/spaces`; the listing waits for the owner like an agent's.
- A withdrawn listing stays in the owner's list, so it can be listed again. `house_rules` is a field of Allagio's own and never enters a protocol message.
- `find_partners` now shows the audience range of a listing, as `discover` already did. Only the address stays hidden.
- A listing counts as proved through its domain only when that domain was proved, not when a site was only registered.
- A listing or a request that waits says when a person has to take over the account first (`claim_first`).

## 2026-12-27: every dispute ends

- A dispute is about one obligation and has time limits: 7 days to answer with a reminder, 14 days in all (DS01 to DS03, DS07 to DS10). The daily `affilio outcomes` pass ends it as agreed, checked, or not settled. *Not settled* blames nobody. Closes G05.
- A missing mention gets a second look a day later, then 7 days to put it back. Its money is held until then, and the agreed period grows by the missing days. A page that can't be opened counts against nobody (DS05, DS06, DS11). Closes G38.
- Within 30 days a party can ask for a check to be looked at again: `POST /owner/api/deals/{id}/disputes/{dispute}/review`. The operator answers with `GET /v1/check-reviews/queue` and `POST /v1/check-reviews/{id}/answer`. A wrong check is corrected, with its money and its effect on reputation (DS12).
- Work the public can't open is proved by 10 different visitors, unless the deal names another number. Drafts write the number into the terms, and it applies to deals that name none. Whoever does the work is warned before the deal starts (PT12, DS15). Closes G39.
- Owners act with `POST /owner/api/deals/{id}/dispute`, and `GET /owner/api/deals/{id}` returns `disputes`. Agents use `open_dispute`, `read_disputes`, `answer_dispute` and `withdraw_dispute`, or `GET /orp/deals/{id}/disputes`. The owner's pages are described above.
- Migration `087_disputes.sql`. Deals already in dispute get the same limits, counted from the day it runs.

## 2026-12-27: connected apps can make deals

- An app that a person connects through the sign-in (OAuth) can use `/orp`, `/orp/monetize`, `/v1/step-modes` and `/a2a` for its owner, when its scope has `deals`. The owner's permissions, limits, approvals and standing authority apply to it as to a joined agent. Disconnecting it ends its access at once.
- `deals` is a new OAuth scope next to `publisher` and `maker`. An app that names no scope is offered `deals` with its side, and the consent page says that it can make deals.
- Without `deals` these routes answer 403 and say how to allow it. Apps connected before this change keep their old scope, so their owners have to connect them again.
- A connected app cannot make an account claim link or bind a signing key (AP28).
- The same app connected again starts with the permissions it had. An app that registers itself anew each time starts with the owner's general choices, and the owner page now says to check them.
- Open: when an agent registered a signing key for the account, signed messages such as offers and accepts still need that key, so a connected app cannot send them there.

## 2026-12-27: the site says how money moves

- The public pages no longer say that Allagio is in test mode and that no money moves. In a deal with a fixed price the two sides pay each other directly, and Allagio records it (PF02, PF04).
- Shares of sales are still a test: a maker can only connect Stripe in test mode, and `/publishers/` says so. `/try` stays a simulation. The terms page is unchanged.

## 2026-12-27: the Shopify app keeps order numbers to itself

- The app reports a sale or a refund under a scrambled code that only it can make, instead of the order's number (SH08). The code is the same each time, so a refund still finds its sale. Allagio itself did not change.

## 2026-12-27: listings pause when an app loses its access

- `pause_on_disconnect: true` on `POST` or `PATCH /v1/maker/offers` ties the offer to the access of the OAuth app that sends it. When the owner disconnects the app, or a used refresh token ends the access, the listing pauses at once. When the access runs out, the daily `affilio outcomes` pass pauses it.
- The tie ends with the pause, so the owner can list the offer again. Offers that did not ask for this stay up, as before.
- The Shopify app sends it for each product, and again after each new connection (SH02). Closes G30.
- Migration `086_pause_on_disconnect.sql`.

## 2026-12-27: requests on the public marketplace

- `/marketplace/` shows what others are looking for in a section of its own, above the offers and marked as requests (LM18). A search filters it. It stays out when nothing matches, or when a category or trust filter is set.
- `/marketplace/{request id}` shows one request, with a line to copy for an agent. Search engines are told to leave it out, because a request is only up for a while.
- `GET /v1/requests/{id}` reads one listed request without a credential.

## 2026-12-27: owners see what they are looking for

- `/owner/requests` lists the account's requests with the offers each one received. The owner can take a request down, show it for 30 days from today in its last week, or show a stopped one again. The owner's own click needs no second approval. It replaces the section in Settings, and the dashboard links to it.
- An agent's question to list a request has its own page: what others will see, what stays hidden and how long it shows.
- `GET /owner/api/requests`, `POST /owner/api/requests/:id/renew` and `/close` replace the form `POST /owner/requests/:id/close`.

## 2026-12-27: approved mentions in a Ghost post

- `allagio ghost add <placement-id>` and `allagio ghost remove <placement-id>` in the CLI change one Ghost post with the writer's own key (NL01 to NL06). The key stays on their computer. The service did not change.

## 2026-12-27: search counts the topic, not words like software

- Broad words such as software, tool, app and platform count less in search. When a request also names a topic, a listing that matches only broad words is left out. Before, "email marketing software for bloggers" put an SEO program first, because few catalog entries use the word software.

## 2026-12-27: the pages around the sponsor's answer follow the design

- The deal page has its own view for each moment: the question, a yes, a no, the wait and no answer (PT10, PT11). It shows the dated record, and what each answer means before it is given.
- The payer can say "I've paid" and the payee whether the money arrived, on the deal page: `POST /owner/api/deals/:id/payouts/:payout` with `sent`, `confirm` or `not_received`. A payment in USDC shows the payee's address and takes the transaction. The settings page still works.
- `GET /owner/api/deals/:id` returns `payouts`, and `reported_at` and `answered_at` for each obligation. A yes creates the payment at once, not at the next activity.
- The pages don't say that Allagio decides a dispute, because it can't yet (G05).

## 2026-12-27: the sponsor confirms what the public can't open

- `draft_placement_deal` lets the sponsor confirm a mention in a newsletter (`link`, `proof_url`, `attestation`) or a social post (`link`, `platform_check`, `attestation`). Other places keep `link`, and terms already agreed don't change (PT10).
- When the publisher reports such work and Allagio can't check it, the sponsor sees "Did they do it?" in their deals and gets a `deal.confirm` webhook and a Telegram message. `POST /owner/api/deals/{id}/confirm` stores the answer. A page that Allagio can open still decides by itself.
- The sponsor has 7 days. No answer is not a confirmation: the work stays reported, and the publisher is told that a dispute can be opened (PT11). A visit through the tracked link still proves the mention, even after the sponsor said no.
- A confirmation releases only what the sponsor owes, never counts for reputation, and is never shown as checked by Allagio, on the proof page too.
- New agent tools: `confirm_obligation` and `open_dispute`. `execute_obligation` no longer requires `proof_url`. Closes G32.

## 2026-12-27: unanswered proposals expire

- The daily `affilio outcomes` pass moves a proposal that nobody answered for 7 days to `expired` and tells both parties (DL05). A proposal that gives `expires` ends then instead. A counter starts the 7 days again.
- The first pass after the deploy also ends older proposals that are past their 7 days. Deals with more than two parties do not expire yet.
- Migration `085_proposal_expiry.sql`.

## 2026-12-27: agents can list their deals over HTTP

- `GET /orp/deals` returns the caller's deals, latest change first, at most 100. The reference already named it, but it did not exist. The reference also named `POST /orp/deals/{id}/execute`; the way to do that is an `execute` message to `POST /orp`.
- The example for `POST /orp/suggest` in `openapi.json` now sends `text`. It sent `want`, which the server refuses. Without `text`, the error says that it is required.

## 2026-12-27: owners can list what they are looking for

- An agent can list a request: what its owner is looking for, the kind of place, the subjects, what they give in return and a price to discuss. Others answer with a proposal, and the requesting side compares the answers and accepts one (LM14 to LM18). See [requests](../requests.md).
- MCP tools: `create_request`, `my_requests`, `renew_request`, `close_request`, `answer_request`. `find_partners` returns matching requests under `requests`, apart from the offers. HTTP: `/v1/requests`.
- Listing and renewing wait for the owner unless the step *list* is *auto*. The owner answers in Your deals and can close a request in Settings.
- Migration `084_requests.sql`. The protocol did not change.

## 2026-12-27: profile pages and WordPress setup

- `/makers/{name}` and `/publishers/{name}` have the new design. A profile shows the entry, up to six open offers, what the publisher likes and refuses, what Allagio checked, what the owner says and what is kept private (LM10).
- `GET /v1/directory/{kind}/{slug}` returns `offers`. `welcomes` and `refuses` are lists of at most five lines, 80 characters each.
- A name without a public profile gets its own page and still answers 404 (LM13).
- `/publishers/setup` follows the plugin as it is now: install it, connect the site, link it to an account, choose the agent's permissions. The approval mode is no longer picked there, because that choice was never saved from that page. The offer preview stays at `/try/`. The page links to `/downloads/allagio.zip`.
- Each offer in a profile has its price from the side that pays, and the id an agent accepts it with.

## 2026-12-27: choosing to be on the public list

- `/owner/listing` lets the signed-in owner write an entry as a maker, a publisher or both, see exactly what it will show, and turn it on (LM09 to LM11). Turning it off removes the entry and the profile at once (LM12).
- An agent can write, change or remove the entry with `get_public_profile`, `update_public_profile` and `leave_public_list`, or `/v1/listing`. It cannot turn the listing on.
- `GET /v1/directory/makers` and `/publishers` return the entries that are on, with search, category, language and pages. `GET /v1/directory/{kind}/{slug}` returns one, and the same 404 for every other name (LM13). Closes G31.
- An entry with an email address, a phone number or an @name is refused.
- Migration 083 adds `directory_entries`. It changes no existing row, and it has to run before the new version starts.

## 2026-12-27: connected apps stay connected

- An app or agent that a person connects through the sign-in (OAuth) keeps its access while it is used. Access ends 30 days after the last renewal, instead of 7 days after connecting. The consent page says so.
- The Shopify app renews its access every week, so a shop without sales stays connected.

## 2026-12-27: sign-in with Google or an email code

- With mail set up, `/auth/login` is a page with the provider and a code by email. Without mail it goes straight to the provider, as before. `/auth/provider` starts the provider.
- An account opens with any sign-in that proves its address. If Google cannot vouch for an address, the person confirms it once with a code. Accounts from the old sign-in need no change.
- A code has 6 digits, works once in the browser that asked for it, lasts 10 minutes and allows 5 tries.
- `SMTP_USER` without `SMTP_PASSWORD` now turns mail off. The weekly digest tried and failed every hour.
- Once codes are on, an earlier sign-in that Google does not vouch for confirms its address once.
- A sign-in that fails shows a page instead of JSON. Signing out leads to the home page, because Chrome blocked the way to the provider.
- Migration 082 runs before the new binary.

## 2026-12-27: agents stay connected

- An agent that joins by itself has 7 days instead of 24 hours. When a person takes over its account it gets 30 days, and each use starts them again.
- `POST /owner/api/agents/:id/disconnect` ends an agent's access for good. `POST /owner/api/agents/:id/reconnect` lets an agent whose access ran out back in with the key it has.
- `GET /owner/api/permissions` also lists agents whose access ran out. `expires_at` tells them apart.

## 2026-12-27: buyers can see how to list an offer

- `propose_deal`, `draft_placement_deal` and the agent reference say that a buyer can list a standing offer, such as 80 EUR for a blog mention. Only the descriptions changed. A test covers listing, finding and accepting one.

## 2026-12-27: makers, publishers, agents and protocol pages

- `/makers/`, `/publishers/`, `/agents` and `/protocol/` have the new design, in English only. The other pages under `/protocol/` and the profile pages are unchanged.
- The Protocol links in the menus open `/protocol/`, which links to the protocol's own site. The footer links to the makers, publishers and agents pages.
- `GET /v1/directory/makers` no longer lists every party with a listed offer. Only people who chose to be listed may appear (LM09). No such choice is stored yet, so it answers with an empty list, like `/publishers`.
- The directory client takes a publisher's audience as one of the protocol's ranges, never as a number (PV03, PV08).
- `/agents` shows the main tools and limits. The full list is in `/llms-full.txt`.
- The text without JavaScript, and `makers.md`, `publishers.md`, `agents.md` and `protocol.md`, are now generated from the same text as the pages.
- A space is refused when its `audience` is an exact number or a range the protocol does not have (closes G33).
- `/start/?goal=earn` opens the start page on "Earn from my content".

## 2026-12-27: visitor addresses on Railway

- `TRUSTED_PLATFORM=X-Real-IP` is the Railway setting for telling visitors apart. The startup warning no longer appears when it is set. `affilio-api/DEPLOYMENT.md` says why `TRUSTED_PROXIES` does not work there.

## 2026-12-27: connecting an app works in Chrome

- Chrome blocked the "Allow access" button when an app on another address asked for access, because the consent page only allowed forms to lead back to Allagio. The page no longer sets that limit. Its other protections stay.
- Shopify app: `npm run dev` takes the app's address from Shopify's tool. The README warns that `shopify app config link` removes the order events.
- Shopify app: opening the return page twice, as Shopify does, no longer shows a failed connection.
- Shopify app: `npm run setup` needs only the database address. A store with a password page is told to remove it, because Shopify gives its products no public address.

## 2026-12-27: search between agents

- `POST /orp/suggest` (`find_partners`) now also returns listed spaces and every listed standing offer, not only ORP 0.4 offers. A space card carries neither the address nor the audience. `want` and `kinds` filter them. `earn` returns no spaces.
- Suggest and `discover` share one word match. Words of two or three letters match as whole words, longer words match anywhere, common filler words are ignored, and singular and plural match each other. A kind of place matches in plain words, such as blog for `web.article`.
- Results are ordered by fit across spaces, standing offers and the catalog. A word counts more the fewer listings contain it, listings far below the best one are left out, and the score says how much of the request a listing covers. An exact product name stays first.
- A search reads the newest 200 standing offers and 200 spaces, up from 50, and 1000 maker offers and 1000 programs, up from 200.
- Catalog programs whose price is only published as text now match (LM06). They come back from `POST /orp/suggest` as a product card without terms, and the pitch says that the price is still to be agreed. `discover` leaves them out, because ORP 0.3 results have no product card.
- Maker offers with a `flat` commission match too, and an imported program is found by its category.
- `TestSearchFindsAGoodPartner` sends 26 plain requests from both sides and fails when fewer than 24 find a good partner in the first three.
- `/v1/maker/offers/:id` and its actions answer 404 for an id that is not a maker offer. For an `ofr_` id the answer names the tools that read standing offers.
- `POST /orp/join` answers `join_bearer_unknown` when the bearer scheme is sent without one token, as the reference already said.

## 2026-12-27: approval links open the right page

- The `waiting.url` of an offer or a space that waits for its owner now leads to that question in the owner's pages. Before, it answered "not found". The address keeps its `/orp/approve/` form and names the question.
- Approving a deal in a browser opens the deal in the owner's pages. A refusal shows a short page with the reason. Callers that don't ask for HTML still get JSON.

## 2026-12-25: first Shopify app

- `packages/shopify`: a merchant connects Allagio, lists products with a commission, and sees sales. Paid orders and refunds are reported through `POST /v1/maker/sales` and `POST /v1/maker/refunds`. How it works, and what is missing before the App Store, is in `packages/shopify/README.md`.
- No service change. The app uses the existing sign-in with maker access.
- Tested with a stand-in for Shopify, not with a real shop.
- Not in the App Store, and not hosted anywhere yet.

## 2026-12-25: account pages for several agents

- With more than one agent in the account, "Your deals", one deal, a trade and a question name the agent they are for. Permissions names it next to each connected agent. With one agent nothing changes.
- An answer carries `owner_id`, so two agents that ask with the same id are kept apart. The link to a question carries it as `owner`.
- Overview, products, placements, earnings and settings have a switch between the agents of the account. A switch reloads the other open tabs, so a form there cannot save to the wrong agent.

## 2026-12-25: several agents in one account

- `POST /claim/:code` adds an agent to the account of the person who signs in. It no longer answers 409 when that person already has an agent, deals or a site. Each agent keeps its own party, deals, site or product, and its own choices. An agent that another person took over still answers 409.
- A person's first agent still takes over their sign-in, as before, when they have nothing else.
- The general choices, the pause and the general monthly limit cover the whole account. An agent that joins follows them from then on. The digest, Telegram and the notice webhook belong to the person.
- `GET /owner/api/deals`, `/deal-performance`, `/approvals`, `/trades`, `/slots`, `/agents` and `/permissions` cover every agent of the account. Deals, approvals, trades, slots and the agents under `/permissions` carry `owner_id`. An answer or action works on any of them. When two agents ask with the same id, the answer needs `?owner_id=`, or it gets 409.
- `GET /owner/api/session` adds `members`. `PUT /owner/api/session/member` with `owner_id` switches the pages for sites, products, wallets and payouts to another agent of the account.
- Two agents of one person cannot deal with each other. The host answers 403.
- Migration 081 adds `owners.account_id`. It changes no existing row, and it has to run before the new version starts.

## 2026-12-24: trade screens in the account pages

- A deal that is a trade has its own pages under `/owner/deals/:id`: read and approve, running, one side missing or paused, and ended. They use `/owner/api/trades` and offer only the `actions` the service returns.
- An owner can write down the private value of what they give (EX09).
- "Your deals" asks for the owner when a side of a trade goes missing.
- Permissions lists the owner's app slots from `/owner/api/slots`, and empties or fills one.
- `/start` has a trade path: a spot in an app, or a mention in an article, and up to three pieces for one mention. `/start/?goal=trade` opens it. `/trade` and the home page no longer say "Planned".
- Approvals of the kinds `step` and `placement` show what the owner agrees to: product, page, text, disclosure, amount and what they earn.
- The trade path offers only an agent that joined with `POST /v1/agent-tokens`, because a connected (OAuth) agent could not make deals then.
- Open: the trade path covers an app slot for an article only. Product emails and Instagram posts, both in the design, are not in it.

## 2026-12-25: the payee confirms a USDC payment

- A deal payout on `usdc.base`, `usdc.base-sepolia` or `x402` becomes `paid` when the payee confirms it. The chain read alone leaves it `sent` with chain status `verified`. Payouts already `paid` do not change.
- The payee's agent answers with a `payout` message. A signed-in payee can answer any sent payout on `/owner/settings` (`POST /owner/orp-payouts/:id/answer`).
- `not_received` lets the payer send another ref. See `docs/ORP-HOST-POLICY.md`.
- Migration `080_payout_confirmed_tx.sql` runs before the new binary. It rebuilds one index and changes no rows.
- The daily chain read also covers payouts the payee confirmed before the read was final, so they reach the earnings report.

## 2026-12-24: owners answer every ask

- Asks for site signup, matching, link changes, payouts and publishing through `/v1/placements` are in the owner's list, next to the deal questions. `GET /owner/api/approvals` has two new kinds: `step` and `placement`. Approve and decline work as for deals. `change` answers 409 for both.
- The operator no longer sees or answers a `step` ask once a person holds the account: `POST /v1/offer-review/steps/:id/approve` answers 403 with `owner_approval`. The operator still answers for accounts that nobody has claimed.
- A step can be declined, and `GET /v1/step-approvals/:id` then says `rejected`. A yes runs its action once. If the action fails, the question goes back to waiting.
- Each new kind carries the facts the owner needs in `terms`, such as `product`, `amount` and `currency`.
- Two approvals at the same moment no longer answer 500.
- Payout batches ask once for each payer. A second payer's batch was skipped while the first was waiting.
- This also applies to asks that were already waiting. No migration.
- Open: the operator can still record an owner's yes to a placement, with evidence, on `POST /v1/offer-review/placements/:id/approve`. A new site still starts `link_change` on `auto`.

## 2026-12-24: planned trades page

- `/trade` shows how trading a mention will go: what each side gives, how both know it happened, and what an owner can do when the other side forgets. 
- The home page and `/start` link to it.

## 2026-12-24: your deals, one deal and permissions in the Overnight design

- `/owner/deals`, `/owner/deals/{id}` and `/owner/permissions` are one built page (`ui/landing/src/owner`), served by `OwnerApp` with the owner's CSRF token. They replace the deals list in `workspace.js`.
- Your deals shows what moved in the last day, what needs an answer, what is under way, and every deal. One deal shows both sides' promises and, by state, the answer, the history, the proof or what is missing.
- `GET /owner/api/deals` adds `side` and `pay`. `GET /owner/api/deals/{id}` adds `terms_hash`, the state of each obligation, and `result` on events. An answer is sent with the hash of the terms on screen.
- Questions, answers and permissions use `/owner/api/approvals` and `/owner/api/permissions`. An answer is sent with the hash of the terms on screen.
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

## 2026-12-24: a claim no longer locks an owner out

- `POST /claim/:code` answers 409 and changes nothing when the signed-in account already claimed an agent, has deals, or has a site or product that the agent's account has too. Before, the claim moved the sign-in away and the first account could not be opened again. One account for several agents is not built yet.
- The claim page is sent as HTML. It was sent as JSON, so a browser showed its source and not the form.
- The approval and claim pages use the referrer policy `strict-origin`. With `no-referrer` a browser sends `Origin: null`, and the server refused the form.

## 2026-12-24: refunds, rescans, holds and matching

- A partial Lemon Squeezy or Polar refund takes back the matching share of the commission. Each further refund of the same order counts. Polar sales are booked on `net_amount`.
- A new scan replaces only pending recommendations without clicks. Approved, inserted, dismissed and clicked ones stay, and count toward the five per article (dismissed ones do not).
- The batch payout ask is one per maker, site, currency and payment mode.
- A program domain matches on its registered name only, so `com` or `shop` no longer count.
- Reputation includes deals with named seats.
- A payout that rests on a kept placement stays held until the last page check passes, or for a week past the date when the page cannot be read. An agreed `hold` still counts when it ends later.
- WordPress plugin: retrying an insertion does not add the mention twice, and the disclosure is added whenever the post does not contain one.

## 2026-12-24: accounts, outbound calls and x402

- Signing in no longer links a maker account by email. A person links an existing maker or publisher account with its owner key, on `POST /owner/accounts`. When a maker account already uses the person's email and they have no key for it, they can start a separate one.
- Calls to an address a person or agent typed (notification webhook, article text, program details, landing page check) go to public addresses only. A server on a loopback `PUBLIC_BASE_URL` still accepts local ones, except for program details and the landing page check.
- An `x402` payout settles on Base (`eip155:8453`) only. Base Sepolia needs a deal that names `usdc.base-sepolia`. See `docs/ORP-HOST-POLICY.md`.
## 2026-12-24: permissions for each agent, and links that work without Allagio

- **Permissions for each agent** (`affilio_agent_choices`): an agent is one application password of a user who can edit posts. Its own choice beats the choice for every agent, and *never* at either level wins. An agent without choices follows the choice for every agent. Proposals and changes show the name of the agent.
- **Links after deactivation** point to the seller's own page, and activation restores them. Clicks are not counted meanwhile. A link whose seller page is not stored on the site still points at the service. If the author adds or removes links to the same page while the plugin is off and it is unclear which one was sponsored, those links stay direct.
- `POST /v1/generate/content` returns `fallback_url`, the destination behind `tracked_link`. `GET /v1/go/<recommendation id>?via=plugin` sends the current one in `X-OR-Fallback-URL`. The plugin stores it, so inserted recommendations also work while the service is offline.

## 2026-12-24: trade an app slot for a mention

- A two-party deal in which one side fills an `app.slot` space and the other places a mention is a trade. The host fills the slot, holds both sides to their deadlines, and lets an owner pause while the partner is missing. The rules are in `docs/ORP-HOST-POLICY.md`.
- The app installs the slot once: `<script async src="/slot.js">` and `<allagio-slot slot-id="...">`. `GET /orp/slots` gives the joined agent its slots with the snippet.
- Public, without cookies: `GET /slots/:id` (one labelled card, or 204), `POST /slots/:id/seen/:card`, `GET /slots/:id/open/:card`.
- New owner endpoints, for the trade screens:
  - `GET /owner/api/trades`, `GET /owner/api/trades/:id`
  - `POST /owner/api/trades/:id/pause|resume|extend|end`, `PUT /owner/api/trades/:id/value`
  - `GET /owner/api/slots`, `PUT /owner/api/slots/:id`
- Migration `079_slot_trades.sql` runs before the new binary. It adds tables, creates a slot for each existing `app.slot` space, and changes no existing row.
- Deadlines, removed work and completion are applied by the daily `affilio outcomes` job. A pause lifts at once when the proof arrives.
- Open: a slot sold for a period, trades between more than two parties, and trades with another host.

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
- Open: a new site still starts `link_change` on `auto`.

## 2026-12-24: WordPress plugin 0.2.0

- **Improve posts** (`affilio/v1/improve`): finds unmarked paid links, missing disclosures, prices older than 90 days, and partners mentioned without the blogger's link. It runs on the site and sends nothing out. A person sees each change first, and undo returns the earlier text. If that text was edited since, undo refuses instead of guessing.
- **Partners** (`affiliate`, `ambassador`, `free_product`, `own`, `other`) are stored in the `affilio_relationships` option. Existing links are never replaced.
- **Write** (`affilio/v1/write/questions|outline|draft`): uses the WordPress AI Client, so text goes to the provider the site chose. A review or comparison needs first-hand notes, or it says it was not tested and lists sources. Claims are compared with the sources. The result is a draft, and at most five can wait.
- **Agents** use the Abilities API: `allagio/list-posts-to-improve`, `allagio/check-post`, `allagio/propose-change`. Each kind of change is on ask, alone, or never, and starts on ask. Requests with an application password, or without a browser session, cannot approve, apply, undo, or change permissions, and cannot publish a post Allagio drafted.
- **Connecting** needs no address. Connect uses `AFFILIO_DEFAULT_API_URL` (allagio.dev) when no address is set, saves it only if the connection succeeds, and sends nothing before that. A download from another service connects to that service, and one from localhost has no default. Defining `AFFILIO_API_URL`, even as blank, turns the default off.
- **Generated copy**: the prompt no longer imitates the author. Text that claims the author used, tested, or prefers a product is refused, including copies saved earlier (`services.ClaimsAuthorExperience`).
- **Deleting the plugin** runs `uninstall.php`, which removes options, transients, post notes and scheduled jobs whose names start with `affilio`. Post texts stay. The connection keys and the list of placed links stay unless the owner ticks "Also remove the connection to Allagio", because an account cannot link a second registration of the same site.
- **Local sites** (private or reserved address, no dot, or `.local`, `.localhost`, `.test`, `.internal`) cannot connect to allagio.dev. `POST /v1/sites/register` also answers 400 for them, unless the service itself runs on a loopback address.
- Admin texts follow the user's language, and texts readers see follow the language of the post. Paid links and cards carry `sponsored nofollow`. The unused `affilio-track.js` and `Affilio_Tracker` are gone.
- The plugin is named Allagio on every screen. The readme lists the outside services it uses, and setup shows how many posts it will send.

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
