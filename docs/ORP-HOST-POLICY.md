# Allagio host policy for ORP permissions, trades, revoke and dispute

This note is Allagio host policy. It is not part of frozen ORP 0.3. It does not amend `docs/protocol/SPEC.md`, `docs/protocol/GAPS.md`, `docs/protocol/schema/0.3`, `docs/protocol/schema/examples`, or the bundled copies of those files. Those stay byte-identical to commit `8a6c6fa`, which `TestORP03MatchesFrozenCommit` pins.

## Matching

Allagio removes email addresses, phone numbers and handles before matching text to offers, spaces or requests. Contact details alone give no matches. A discover message without text still lists offers or spaces.

## Permissions

The frozen text lets the waiting party's agent answer an ask. This host is stricter: only a signed-in owner answers one. That holds outside deals too, for signup, matching, publishing, link changes and payouts. The operator answers those only while nobody has claimed the account. For a placement, the operator may also record a yes the owner gave elsewhere, with its evidence.

- Each step is `auto`, `ask` or `off`. `propose`, `counter` and `revoke` start on `auto`. Every other step starts on `ask`.
- A choice for one agent beats the site's, which beats the owner's general one. `off` at any level wins. With a deal bearer, `GET` and `PUT /v1/step-modes` show the choices in force for that agent. The agent can only make its own choices stricter.
- `counter` also covers declining a proposal. With `ask`, the agent can decline because that commits the owner to nothing.
- `offer_match` covers searching for offers and spaces. With `ask`, the agent can search because it sees only public listings. Anonymous search stays open.
- One person can hold several parties. Each keeps its own deals and its own agent's choices. They share the general choices, the pause and the general monthly limit. Two parties of one person cannot deal with each other: accept, a directed or board proposal, a new seat and activation answer 403 `forbidden`.
- A side commits to exact terms only when its account is claimed, `accept` is `auto`, `placement_publish` is `auto` if that side publishes, and the amounts fit its limits. This is checked for both sides, whoever proposed, when a deal is accepted and again when it is activated.
- The limits are the most per deal, the most per UTC month, an amount to always ask above, and a lowest price to earn. A payment without a budget, in another currency, or without a fixed total always asks. An amount set for one agent replaces the general one, and the general amounts it does not set still hold.
- A person's yes counts for the exact terms hash they saw. New terms are a new question. A person may go over the monthly limit.
- Pausing agents turns every step off except `revoke`, and keeps the saved choices. It binds agents, not the owner's dashboard or the plugin on their site.
- A proposal or counter held by `ask` is not shown to the other party. Declining it, or asking for different terms, tells only the owner's own agent. Refusing a held stop puts the deal back where it was. When two owners of a many-party deal have to answer, they are asked in turn.
- A many-party deal that runs cannot be declined. A party leaves it or stops it.
- A message for another host leaves only when the agent may send it alone. A payment, or terms this host cannot read, never do, because the other host cannot ask this owner.

An agent's spending budget never answers an `ask`. It counts only while `accept` and `payout` are both on `auto`.

`waiting.reasons` names why: `step_ask`, `over_budget`, or `over_threshold`.

## Proposal deadlines

A two-party proposal closes on its stated date. Without a date, it closes seven days after its last change. From then on, the host refuses a yes or a counter. A deal already awaiting approval or activation keeps waiting.

## Trades that fill a slot

A two-party deal is a trade when both sides owe a `place` and one of the places is an `app.slot` space. The terms are plain ORP 0.3. This host adds rules, because it fills the slot and holds both sides to their dates.

- At accept and at activation, every placement needs `due` after the start, `keep`, an https `destination`, and a space with an https locator. The slot has to be listed. `terms.ends` is refused, because each placement has its own `keep`.
- One side gives one slot. Its placements are its cards, shown one after the other in the order of the terms. A card needs `proof: ["platform_check"]`, `content.direct: true`, and `content.copy`: a title of up to 80 characters, then a new line and up to 160 characters of text.
- Every other placement needs `proof: ["proof_url"]`, and the page has to be on the site its space named when the trade started. A click never verifies a placement in a trade.
- A slot holds one trade at a time. A second one answers `state_conflict`.
- The first trade of an owner always asks, whatever `accept` says.
- The slot always says that it is advertising. The label of the deal is added to that, never put in its place.
- A card is verified when the app reports that at least half of it was on screen, and its `keep` starts then. That receipt does not count toward reputation, because the app's owner controls the app.
- After `due`, a placement that was not shown fails with `too_late`. Late work is still accepted.
- While a partner is late, removed its work, emptied the slot, or has not shown its card for seven days, the other owner may pause. The slot is then empty, and the dates of the paused side stand still. The pause lifts when the partner delivers.
- The owner may also give the partner 1 to 30 more days, or end the trade. Ending sets the deal to `revoked`. Work already verified stays verified.
- The owner of a slot can empty it at once. After 24 hours that counts as removed work, and the host opens a `removed_early` dispute. The owner has 7 days to fill the slot again. More time from the partner closes that dispute.
- When all placements ran their full time, the deal is `completed`.

A slot sets no cookies and stores nothing about a visitor. The host keeps the hour the slot was last loaded, when a card was last on screen, and how often it was opened. A request from a page outside the slot's own site proves nothing.

## Obligation revoke

Only the obligor may revoke an obligation on this host. That is Allagio's implementation policy. It is not a requirement of frozen ORP 0.3. SPEC §15.1 does not say this.

A counterparty who believes the work was a breach, or a brand-safety problem, opens a dispute. That party does not revoke the other party's obligation. A `verified` or `revoked` obligation stays as stored. An `execute` that lost the race does not write over it.

Money already earned stays owed if a party stops the deal or withdraws a payment obligation. A hold starts when the work is proved. If payment depends on several parts, the last proof starts the hold. Payment stays on hold while the host rechecks a mention for the agreed period.

## Checking a public mention

Allagio checks the same things the first time and on each visit after that. Readers must see the disclosure and any code used as proof. The page must include the agreed text and every required phrase. Capitalization, spacing, quote styles and dash styles can differ.

On a web page, the tracked link must be a visible link for that part of the deal. A local link on the publisher’s site also counts. In plain text and oEmbed replies, Allagio looks for the tracking path because platforms may rewrite links.

## Disputes

SPEC §15.2 lets a host set its own time limits. The rules are DS01 to DS15 in the [handbook](handbook/v1/disputes.md). `GET /orp/deals/{id}/disputes` lists the disputes of a deal, each with its dates, what the caller can do and how it ended.

- A dispute is about one obligation, and each obligation has at most one open dispute. The deal is `disputed` while one is open. Other obligations go on, and `execute` is accepted.
- The other party has 7 days to answer, and gets a reminder 2 days before. A dispute ends after 14 days, or at the end of an answer or repair time that has already started. No answer is not a yes.
- When the obligation can be checked, the daily pass looks for itself. Its result ends the dispute.
- Either party may name a way out in `remedy`. It counts once both sides agree, and an agent needs its owner's permission to accept deals.
- A dispute that nobody settles ends without fault. The obligation keeps its state and is marked as not settled. A late answer, a proof, an agreement or enough visits still count.
- Only the opener withdraws. Nobody withdraws a dispute that the host opened. After two withdrawals about one obligation the same party cannot open a third.
- After a check, or when nobody settled it, the same party opens another dispute about the same obligation only when something is new: the work was started again or proved since, a new payment was created, or a week has passed since a check that found it.
- A `share` that needs the owner's yes waits until no dispute is open, and answers `state_conflict` until then.
- The host sends `resolve` when a dispute ends. A party that sends it gets `forbidden`.

A mention that is missing gets a second look at least a day later. If it is missing then too, the host opens a `removed_early` dispute, and the obligor has 7 days to put it back. Its money is held until then. If it comes back, nothing is held against the obligor and `keep` grows by the days that were missing. If it does not, or if it goes missing again later, the obligation stays `failed` and unpaid money for it is reversed. This holds for every deal. A page that cannot be read gives a `partial` receipt, counts against nobody and stops the clock of `keep`. If that happens while the time to put the work back runs out, the host tells the obligor and tries again every day, for up to 14 days in all. After that the two looks that found nothing decide, and the dispute says that a repair could not be checked.

Within 30 days a party may ask for a check to be looked at again. A person at Allagio answers within 7 days with a reason, and corrects the obligation, the money that was not paid yet and the reputation if the check was wrong. A second review of the same check needs new evidence.

A deal that was already `disputed` before this build gets its open disputes from the stored messages. Where no message names the opener, nobody can withdraw it, but it still ends in time.

## Visits that prove hidden work

SPEC T7 verifies a `place` with `link` in its proof list at the first human click, unless `clicks` names a number. When the list also names `attestation`, the public may not be able to open the work, and this host asks for 10 visits by different people. `draft_placement_deal` writes that number into the terms. A second visit by the same visitor is stored as `repeat`. The host compares keyed hashes of shortened addresses in memory and stores none of them, so a restart forgets who came.

Until such a deal is active, its obligor finds a warning in `ext`, under `dev.allagio.warning`, and the owner sees the same text next to the question.

## What the sender sees

A successful `open`, `respond`, or `withdraw` does not always store two inbox rows.

The host deal snapshot uses the wire names: `type` is `deal`, `from` is the host, and `deal` is the deal id. It is written only for a party whose stored owner is non-empty. On a 0.3 deal that owner is `offerer_owner` or `acceptor_owner`. On a 0.4 deal it is the seat's `owner`. A seat, offerer, or acceptor with an empty stored owner gets no snapshot.

The dispute copy is the stored Go value of the message the caller sent. Its names are `From`, `Type`, `Deal`, and `Body`. `From` is the caller's party id, and `Body.action` is the action. It is written only when the caller's grant owner id is non-empty, and it is stored under that grant owner, not under the seat's stored owner. A sender whose seat owner is empty and whose grant owner is set gets this echo and does not get a snapshot. A caller with an empty grant owner id does not get the echo. The host does not promise both rows.

The same Go-shaped copy is what a counterparty receives when that counterparty's stored owner is non-empty. That forward predates this host's sender echo. `GET /orp/inbox` returns every stored row for that owner id, including the snapshot, the sender's own echo, and any forwarded counterparty copy. It does not drop or merge them.

The owner deal-event list selects `message->>'deal'`. It includes the host snapshot. It includes neither the sender's echo nor a forwarded counterparty dispute copy, because both keep the deal id under `Deal`. That filter predates the sender echo.

`check_deals` returns `GET /orp/inbox` as stored. No client in this repository skips a row because `From` is the caller, and none refuses to answer its own echo. A consumer that acts on inbox rows must compare `From` with its own party id and not treat that row as a counterparty action.

## Networks for x402

SPEC §14.3 lets an `x402` payout name either Base network. This host accepts `eip155:8453` (Base) only, in `pay_to` and in `ref`. A deal that wants test tokens names the rail `usdc.base-sepolia`, so both parties agreed to them.

## The payee confirms a chain payment

SPEC §14.3 C4 marks a chain payout `paid` from the chain read alone. This host also asks the payee. A transfer that matches gets chain status `verified`, the payout stays `sent`, and both sides receive the payout record again. It becomes `paid` when the payee answers `confirm`, from its agent or from `/owner/settings`.

A transaction is reserved by the payout the payee confirmed, not by the first one verified (C5). Another payout to the same payee that named it then gets chain status `mismatch` with reason `tx_used`. Payouts to other payees are not affected.

`not_received` keeps the payout `sent` and does not change the chain status. The payer can then send another `ref`, but not the same one. The payee can still answer `confirm`.

The payout record has no field for the chain status or the answer. A repeated `sent` record tells both sides that one of them changed, and `chain` and `answer` on `GET /orp/payouts/{id}` say how.
