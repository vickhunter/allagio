# Allagio host policy for ORP permissions, trades, revoke and dispute

This note is Allagio host policy. It is not part of frozen ORP 0.3. It does not amend `docs/protocol/SPEC.md`, `docs/protocol/GAPS.md`, `docs/protocol/schema/0.3`, `docs/protocol/schema/examples`, or the bundled copies of those files. Those stay byte-identical to commit `8a6c6fa`, which `TestORP03MatchesFrozenCommit` pins.

## Permissions

The frozen text lets the waiting party's agent answer an ask. This host is stricter: only a signed-in owner answers one. That holds outside deals too, for signup, matching, publishing, link changes and payouts. The operator answers those only while nobody has claimed the account. For a placement, the operator may also record a yes the owner gave elsewhere, with its evidence.

- Each step is `auto`, `ask` or `off`. `propose`, `counter` and `revoke` start on `auto`. Every other step starts on `ask`.
- A choice for one agent beats the site's, which beats the owner's general one. `off` at any level wins. An agent may make a choice stricter, never looser.
- One person can hold several parties. Each keeps its own deals and its own agent's choices. They share the general choices, the pause and the general monthly limit. Two parties of one person cannot deal with each other: accept, a directed or board proposal, a new seat and activation answer 403 `forbidden`.
- A side commits to exact terms only when its account is claimed, `accept` is `auto`, `placement_publish` is `auto` if that side publishes, and the amounts fit its limits. This is checked for both sides, whoever proposed, when a deal is accepted and again when it is activated.
- The limits are the most per deal, the most per UTC month, an amount to always ask above, and a lowest price to earn. A payment without a budget, in another currency, or without a fixed total always asks. An amount set for one agent replaces the general one, and the general amounts it does not set still hold.
- A person's yes counts for the exact terms hash they saw. New terms are a new question. A person may go over the monthly limit.
- Pausing agents turns every step off except `revoke`, and keeps the saved choices. It binds agents, not the owner's dashboard or the plugin on their site.
- A proposal or counter held by `ask` is not shown to the other party. Declining it, or asking for different terms, tells only the owner's own agent. Refusing a held stop puts the deal back where it was. When two owners of a many-party deal have to answer, they are asked in turn.
- A many-party deal that runs cannot be declined. A party leaves it or stops it.
- A message for another host leaves only when the agent may send it alone. A payment, or terms this host cannot read, never do, because the other host cannot ask this owner.

`waiting.reasons` names why: `step_ask`, `over_budget`, or `over_threshold`.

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
- The owner of a slot can empty it at once. After 24 hours that counts as removed work, and the host opens a `removed_early` dispute. More time from the partner closes that dispute.
- A page that answers 404 or 410 on two checks in a row counts as removed. This holds for every deal.
- When all placements ran their full time, the deal is `completed`.

A slot sets no cookies and stores nothing about a visitor. The host keeps the hour the slot was last loaded, when a card was last on screen, and how often it was opened. A request from a page outside the slot's own site proves nothing.

## Obligation revoke

Only the obligor may revoke an obligation on this host. That is Allagio's implementation policy. It is not a requirement of frozen ORP 0.3. SPEC §15.1 does not say this.

A counterparty who believes the work was a breach, or a brand-safety problem, opens a dispute. That party does not revoke the other party's obligation. A `verified` or `revoked` obligation stays as stored. An `execute` that lost the race does not write over it.

## Dispute withdraw

SPEC §15.2 says the opener may withdraw. This host names the opener from stored dispute messages. Message ids are unique per sender.

A deal that is `disputed` and whose stored history is missing or ambiguous stays `disputed`. Withdraw answers HTTP 409 `state_conflict` with `The host cannot tell who opened this dispute.` The host does not guess the opener and does not repair the history. A later deploy must not backfill, rewrite, or delete those rows in order to make withdraw succeed. The cases are listed under [Missing or ambiguous history](#missing-or-ambiguous-history). Every one of them is that 409.

When the history names one opener and the caller is someone else, withdraw answers HTTP 403 `Only the opener may withdraw.` The deal stays `disputed`. That 403 is not used for a missing or ambiguous history.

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

## Missing or ambiguous history

The replay reads `orp_inbox` rows whose `type` or `Type` is `dispute` and whose `deal` or `Deal` is this deal, ordered by inbox `id`. Other inbox rows are ignored. `respond` is skipped and is not itself a rejection. A later copy of the same sender and message id with the same action is skipped, even when other fields differ. The host does not compare the rest of the body.

The history is missing or ambiguous, and withdraw uses the cannot-tell 409 above, when any of these is true:

- The query returns no row.
- A row is not JSON, or is not an object.
- `id` and `ID` are both non-empty and differ, or neither is a non-empty string.
- `from` and `From` are both non-empty and differ, or neither is a non-empty string.
- `type` and `Type` are both non-empty and differ, or the value that is used is not `dispute`.
- `body` and `Body` are both objects and their `action` strings differ, or neither is an object.
- `action` is missing or not a non-empty string.
- `from` is not exactly one party on the deal. On a 0.3 deal it is neither the offerer nor the acceptor. On a 0.4 deal the parties document does not decode, or that id is not on exactly one seat. A message from a non-party is this case.
- The same sender and message id appear again with a different action.
- `action` is not `open`, `withdraw`, or `respond`. `respond` was already skipped. Any other action, including `resolve`, rejects the history.
- A `withdraw` is seen while no dispute is open. That includes a withdraw with no earlier open, and another withdraw after one already closed the open.
- An `open` is seen while a dispute is already open.
- The rows that remain include no applied `open`. A history of only `respond` ends here.

If that replay produces an opener who is not exactly one party on the deal, the same cannot-tell 409 is used.

A history that applied an `open` and a later `withdraw`, and hit none of the rejections above, is not missing or ambiguous. Withdraw then answers HTTP 409 `The deal is in the wrong state.` The deal stays `disputed`. The host still does not guess or repair. A missing deal row uses that same wrong-state 409. A database error is HTTP 500. Neither of those is the cannot-tell result.

## Before the next deploy

Before this build is deployed, count the hosted deals in state `disputed` for which the replay above is the cannot-tell result. The count is read-only: `SELECT` only. No `UPDATE`, no `DELETE`, no snapshot restore, and no repair.

This run did not query the hosted database and did not deploy.
