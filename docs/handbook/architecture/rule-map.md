# Rule map

Where each rule that is built today lives. The second column is a file under `affilio-api/internal`, unless it starts with `affilio-wp`, `packages` or `cli`, then a name to search for in it. The check in `test/` fails when the name is no longer there.

Rules tagged `Recommended` are not listed unless part of them is built. Differences are in [gaps](gaps.md).

| Rule | Where |
|---|---|
| AP01 | `database/step_modes.go` `LoadStepModes` |
| AP02 | `handlers/deal_permissions.go` `commitmentFor` |
| AP03 | `handlers/deal_permissions.go` `func needsPerson` |
| AP04 | `database/step_modes.go` `ValidStepMode` |
| AP05 | `entry/mode.go` `AgentMaySetMode` |
| AP06 | `database/step_modes.go` `filled` |
| AP07 | `database/step_modes.go` `A site row wins over an owner-wide row` |
| AP08 | `handlers/agent_join.go` `func (h *AgentEntry) mintJoinToken` |
| AP09 | `handlers/orp_claim.go` `24 * time.Hour` |
| AP10 | `database/standing_authority.go` `StandingPolicy` |
| AP11 | `database/permissions.go` `AskAboveMinor` |
| AP13 | `database/step_modes.go` `StepPropose` |
| AP14 | `database/step_modes.go` `func defaultStepMode` |
| AP15 | `handlers/orp_deal.go` `openTestDeals` |
| AP17 | `handlers/deal_permissions.go` `!p.Claimed` |
| AP18 | `handlers/deal_permissions.go` `func (h *ORPHost) dealSides` |
| AP19 | `database/permissions.go` `func (d *DB) LoadPermissions` |
| AP21 | `database/accounts.go` `func joinAccount` |
| AP22 | `database/agent_access.go` `AgentJoinTTL` |
| AP23 | `database/agent_access.go` `func (d *DB) keepAgentConnected` |
| AP24 | `database/agent_access.go` `func (d *DB) ReconnectAgent` |
| AP25 | `database/agent_access.go` `func (d *DB) DisconnectAgent` |
| AP26 | `handlers/owner_deal_actions.go` `func (h *HostedHandler) acceptOwnerDeal`, `handlers/owner_deal_actions.go` `func (h *HostedHandler) reportOwnerWork` |
| AP27 | `database/agent_join.go` `func (d *DB) DealBearer` |
| AP28 | `handlers/orp_claim.go` `if !grant.Join` |
| AP29 | `database/owner_day.go` `func (d *DB) CommittedThisMonth`, `database/owner_day.go` `func (d *DB) EarnedThisMonth` |
| AP30 | `handlers/agent_acts.go` `func agentAct`, `handlers/agent_acts.go` `func (h *HostedHandler) undoAct` |
| LM01 | `handlers/offers.go` `Every submission lists` |
| LM02 | `services/readiness.go` `Assess` |
| LM03 | `handlers/listing_review.go` `failedListingCheck` |
| LM04 | `services/site_profiler.go` `RelevanceFloor` |
| LM05 | `database/product_verification.go` `refreshOfferTrust` |
| LM09 | `database/directory.go` `func (d *DB) Directory(` |
| LM10 | `database/directory.go` `func (d *DB) ListInDirectory` |
| LM11 | `handlers/directory.go` `type directoryView struct` |
| LM12 | `database/directory.go` `func (d *DB) LeaveDirectory` |
| LM13 | `database/directory.go` `func (d *DB) DirectoryProfile` |
| LM06 | `orp/suggest.go` `func openPriceCard` |
| LM14 | `handlers/requests.go` `func (h *ORPHost) answerRequest` |
| LM15 | `handlers/requests.go` `func (b requestBody) problem` |
| LM16 | `handlers/requests.go` `func (h *ORPHost) requestListing` |
| LM17 | `database/requests.go` `MaxOpenRequests` |
| LM18 | `orp/suggest.go` `func RequestListing`, `handlers/marketplace_page.go` `func (h *HostedHandler) marketRequestBlock` |
| LM19 | `handlers/spaces.go` `func (f spaceForm) problem` |
| LM20 | `handlers/owner_deal_actions.go` `func (h *HostedHandler) dealPlaces` |
| LM21 | `handlers/orp_space.go` `func (h *ORPHost) spaceVerified` |
| LM22 | `handlers/spaces.go` `func (h *HostedHandler) withdrawOwnerSpace` |
| LM23 | `handlers/owner_answers.go` `func (h *HostedHandler) settlePlace` |
| LM24 | `handlers/owner_answers.go` `func (h *HostedHandler) answerAsOwner` |
| LM25 | `handlers/matches.go` `func (h *HostedHandler) ownerMatches` |
| LM26 | `handlers/matches.go` `below_lowest`, `handlers/matches.go` `func (h *HostedHandler) hideMatch` |
| DL01 | `handlers/orp_deal.go` `terms_hash does not match the terms` |
| DL02 | `handlers/orp_deal.go` `rounds >= 20` |
| DL03 | `handlers/orp_deal.go` `A party cannot accept its own offer` |
| DL05 | `database/proposal_expiry.go` `func (d *DB) ExpiredProposals` |
| DL07 | `handlers/orp_trust.go` `UpdateState: "revoked"` |
| DL08 | `handlers/orp_trust.go` `Work already verified stays verified` |
| DL09 | `handlers/orp_trust.go` `Only the obligor may revoke this obligation` |
| DL10 | `handlers/disputes.go` `func (h *ORPHost) sweepDisputes` |
| DL11 | `handlers/disputes.go` `Only the opener may withdraw` |
| DL13 | `handlers/deal_pages.go` `func (h *HostedHandler) sayYesToDealPage` |
| DL14 | `handlers/deal_pages.go` `func (h *HostedHandler) finishedFacts`, `database/deal_pages.go` `func (d *DB) CountsInPublic` |
| DL15 | `handlers/deal_pages.go` `func (h *HostedHandler) AnswerDealPage` |
| DL16 | `database/deal_pages.go` `func (p *DealPage) AgreedOn`, `handlers/deal_pages.go` `func clearAnswers` |
| DL17 | `handlers/deal_pages.go` `func (f finishedFacts) page` |
| DL18 | `handlers/deal_pages.go` `func lastLook` |
| DL19 | `handlers/deal_pages.go` `func (h *HostedHandler) withdrawDealPage` |
| DL20 | `handlers/deal_pages.go` `noPublishedDeals` |
| DS01 | `handlers/disputes.go` `func (w *disputeWork) openByParty` |
| DS02 | `handlers/disputes.go` `answerWindow` |
| DS03 | `handlers/disputes.go` `func (w *disputeWork) propose` |
| DS04 | `handlers/disputes.go` `func (w *disputeWork) checkable` |
| DS05 | `handlers/disputes.go` `func (w *disputeWork) sawMissing`, `handlers/disputes.go` `func (w *disputeWork) sawUnreadable` |
| DS06 | `handlers/disputes.go` `func (w *disputeWork) startRepair` |
| DS07 | `handlers/disputes.go` `func (w *disputeWork) expire` |
| DS08 | `handlers/disputes.go` `func (w *disputeWork) leaveUnsettled` |
| DS09 | `handlers/disputes.go` `func (w *disputeWork) isPay` |
| DS10 | `handlers/disputes.go` `No answer is not taken as a yes` |
| DS11 | `handlers/orp_trust.go` `func (h *ORPHost) repEvents` |
| DS12 | `handlers/check_reviews.go` `func (h *HostedHandler) askReview` |
| DS15 | `orp/hidden_work.go` `func ConfirmWarning` |
| DS16 | `handlers/disputes.go` `func (w *disputeWork) extendRepair` |
| DS17 | `handlers/disputes.go` `func (w *disputeWork) renewed` |
| PT01 | `handlers/placements.go` `disclosure` |
| PT02 | `database/placements.go` `placementTermsSQL` |
| PT03 | `handlers/step_modes.go` `choosePublish` |
| PT04 | `handlers/orp_proof.go` `recheckSchedule` |
| PT05 | `handlers/orp_deal.go` `tracking` |
| PT06 | `database/orp_store.go` `ORPRepeatWindow` |
| PT07 | `handlers/orp_many.go` `func (h *ORPHost) Go` |
| PT08 | `orp/reputation.go` `platform_check` |
| PT09 | `orp/reputation.go` `repHalfLifeDays` |
| PT10 | `handlers/orp_confirm.go` `func startConfirmation` |
| PT11 | `handlers/orp_confirm.go` `confirmWindow` |
| PT12 | `orp/hidden_work.go` `func VisitsNeeded`, `handlers/visitors.go` `type visitorSet` |
| EX01 | `orp/trade.go` `func TradePlaces` |
| EX02 | `orp/trade.go` `func SlotLabel` |
| EX04 | `handlers/trades.go` `func (w *tradeWork) pause` |
| EX05 | `handlers/slots.go` `func (h *ORPHost) SlotOpen` |
| EX06 | `database/trades.go` `func (d *DB) SetSlotEmpty` |
| EX07 | `database/trades.go` `func (d *DB) HasTraded` |
| EX09 | `database/trades.go` `func (d *DB) SetTradeValue` |
| EX10 | `database/trades.go` `trades_one_partner` |
| EX11 | `handlers/trades.go` `func (w *tradeWork) shown` |
| EX12 | `handlers/trades.go` `func (h *ORPHost) planTrade` |
| PF01 | `database/placements.go` `service_fee_percent_of_commission` |
| PF02 | `orp/payouts.go` `PlannedPayout` |
| PF03 | `database/orp_payouts.go` `AdvanceORPHolds` |
| PF04 | `handlers/orp_payouts.go` `not_received` |
| PF05 | `database/attribution.go` `refundWindowDays` |
| PF06 | `database/attribution.go` `RecordPartialRefund` |
| PF07 | `handlers/webhooks.go` `unattributed: ref does not match a click` |
| PF08 | `database/attribution.go` `ClearConversionFlag` |
| PF09 | `orp/payouts.go` `PlanPayouts` |
| PF11 | `handlers/orp_deal.go` `newTestDeal` |
| PV03 | `orp/envelope.go` `checkSpaceAudience` |
| PV04 | `services/draft_pii.go` `StripDraftPII` |
| PV05 | `handlers/stats.go` `PublicDeals` |
| PV06 | `handlers/go_privacy.go` `PurgeClickSignals` |
| PV08 | `orp/envelope.go` `audienceSizes` |
| PV09 | `database/agent_entry.go` `const publicDeals` |
| WP01 | `affilio-wp/includes/class-affilio-writer.php` `keep_agent_drafts_unpublished` |
| WP02 | `affilio-wp/includes/class-affilio-writer.php` `WAITING_LIMIT` |
| WP03 | `affilio-wp/includes/class-affilio-writer.php` `require_evidence` |
| WP04 | `services/author_experience.go` `ClaimsAuthorExperience` |
| WP13 | `affilio-wp/includes/class-affilio-changes.php` `PERMISSIONS_OPTION` |
| WP14 | `affilio-wp/includes/class-affilio-changes.php` `public static function undo` |
| WP15 | `affilio-wp/includes/class-affilio-portability.php` `release_links` |
| WP16 | `affilio-wp/includes/class-affilio-listing.php` `private function render_form` |
| WP17 | `affilio-wp/includes/class-affilio-listing.php` `private function render_listing` |
| SI01 | `handlers/sign_in.go` `func (h *HostedHandler) SendEmailCode` |
| SI02 | `services/owner_login.go` `func NewOIDCLogin` |
| SI03 | `services/owner_login.go` `a verified email is required` |
| SI04 | `services/owner_login.go` `func googleProvesMailbox` |
| SI05 | `database/sign_in.go` `func signInOwner` |
| SI06 | `database/sign_in.go` `EmailCodeTries` |
| SI07 | `handlers/sign_in.go` `func (h *HostedHandler) sendCode` |
| SH02 | `packages/shopify/app/shop-data.server.ts` `closeUninstalledShops`, `packages/shopify/app/connection.server.ts` `export async function closeConnection`, `database/agent_access.go` `PauseOffersWithoutAccess` |
| SH03 | `packages/shopify/app/order.ts` `COUNTED_STATUSES` |
| SH04 | `packages/shopify/app/order.ts` `export function clickIds` |
| SH05 | `packages/shopify/app/order.ts` `export function goodsAmounts` |
| SH06 | `packages/shopify/app/order.ts` `export function goodsAmounts` |
| SH07 | `packages/shopify/app/listings.server.ts` `MAX_REFUND_WINDOW_DAYS` |
| SH08 | `packages/shopify/app/secrets.server.ts` `export function orderCode` |
| SH10 | `services/readiness.go` `func (f *ShopFacts) apply`, `packages/shopify/app/listings.server.ts` `function shopFacts` |
| SH11 | `packages/shopify/app/listings.server.ts` `function visitAddress` |
| SH12 | `packages/shopify/app/listings.server.ts` `function visitAddress` |
| NL01 | `cli/lib/ghost.mjs` `async function addPlacement` |
| NL02 | `cli/lib/ghost.mjs` `savePost(post, content)` |
| NL03 | `cli/lib/ghost.mjs` `GHOST_ADMIN_API_KEY` |
| NL04 | `cli/lib/ghost.mjs` `node.type === 'paywall'` |
| NL05 | `cli/lib/ghost.mjs` `async function removePlacement` |
| NL06 | `cli/lib/ghost.mjs` `post.status !== 'published'` |
