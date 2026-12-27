# Gaps

Where a rule, the code and the protocol do not agree. Read from the code on 24 December 2026, and G31 to G35 on 27 December. The rule wins in every row, unless the owner changes it. An agent may add a row.

Paths start at `affilio-api/internal`, unless they start with `affilio-wp` or `packages`. G18 to G35 were read, not tested.

| Code | Rules | The rule says | The code does | Where | Suggested fix |
|---|---|---|---|---|---|
| **G04** | PF01 | Every record says 0% | The terms of a placement record a 10% service fee | `database/placements.go` `service_fee_percent_of_commission` | Drop it |
| **G05** | DL10 | The operator can decide a dispute | Every attempt to resolve is refused, and there is no operator action | `handlers/orp_trust.go` `resolver resolves a dispute` | Build the operator action |
| **G06** | DL06 | A finished deal is completed | Only a trade that fills a slot is set to completed. Other deals stay active | `handlers/trades.go` `w.end("completed")` | Set it when the last obligation and payment are done |
| **G07** | DL05 | Unanswered proposals expire | The state is read but never set | `database/orp_outcomes.go` `'expired'` | Expire on a daily pass |
| **G08** | LM06 | Offers with a price on request can match | An agent's search shows them and says the price is still to be agreed. The search for placements still accepts only percentage and fixed prices | `database/payment_connections.go` `('percentage','flat')` | Let them match, and mark the price as open |
| **G11** | AP12, AP06 | One set of words and one starting point | *manual, auto, yolo* exist beside *auto, ask, off*. Some ways of connecting start on *yolo* | `entry/mode.go` `DefaultMode` | Keep one set. Convert the other |
| **G14** | PF10 | Terms that cannot be settled are refused | Prices per click or per sale are accepted, and no payment is ever planned | `orp/payouts.go` `PlanPayouts` | Refuse them when they are proposed |
| **G15** | PV02 | Party names are random and not derived from anything | The name contains the account's internal identifier | `orp/snapshot.go` `OwnerFromParty` | Check with the protocol whether this is allowed |
| **G16** | PR01 | Deals between hosts are not in the protocol yet | Messages from other hosts are accepted and passed on | `handlers/orp_federation.go` `relayForeign` | Decide in the protocol first |
| **G17** | DL04 | Nobody deals with themselves | Agents in one account cannot deal with each other. A person who signs in with two different addresses is not noticed | `database/accounts.go` `func (d *DB) HoldsAnother` | Decide what else shows that two accounts belong to one person |
| **G18** | EX01 | An app slot can be agreed and filled | A trade of a slot for a placement fills it. A slot sold for a period, without a placement in return, does not | `orp/trade.go` `func TradePlaces` | Fill the slot for a paid period too (UC08) |
| **G19** | EX04 | A missed deadline lets the other side pause | This works for a trade that fills a slot. For other deals the deadline is read and stored, and nothing acts on it. The protocol says the obligation fails | `orp/terms.go` `obj["due"]` | Use the trade's deadlines for every exchange |
| **G20** | EX11 | A placement is proved when it was seen in place | This holds for a trade that fills a slot. In other deals without a click target, one visit by a person verifies it | `database/orp_store.go` `target := 1` | Check the page for exchanges without a slot too |
| **G21** | EX05 | An identifier is added only with the visitor's agreement | Every live tracked link adds one, as the protocol requires (section 10, T3) | `handlers/orp_many.go` `param = "via"` | Needs a change in the protocol: a link that only counts |
| **G24** | AP16 | The owner sees starting choices, and link changes start on *ask* | A new site starts with link changes on *auto*. The owner's permissions page shows matching, negotiating, accepting and publishing. It leaves out listing, link changes, paying, sharing data and stopping | `database/step_modes.go` `seedNewSitePublishAsk` | Decide first who answers for an account nobody has claimed. Starting on *ask* today would leave its agent waiting for the operator |
| **G26** | WP01, WP02 | Only a person publishes a new post, and posts are not generated in bulk | An agent cannot publish a draft that Allagio wrote, and five such drafts can wait per author. An agent with its own publishing rights in WordPress can still publish other posts directly | `affilio-wp/includes/class-affilio-writer.php` `keep_agent_drafts_unpublished` | Advise owners not to give an agent publishing rights in WordPress |
| **G27** | WP15 | Links work if the plugin is removed, or Allagio is offline | With the plugin off, links go to the seller's own page. A link whose seller page was never stored on the site still goes through Allagio | `affilio-wp/includes/class-affilio-go.php` `cached_fallback` | Store the seller's page of older links when the plugin next reaches Allagio |
| **G30** | SH02 | Removing the Shopify app pauses its listings | If the merchant is signed out of Allagio when they remove the app, their listings stay up | `packages/shopify/app/shop-data.server.ts` `closeUninstalledShops` | Make the sign-in last longer, or let Allagio pause the listings itself |
| **G36** | LM14 to LM18 | An owner can list a request, and others answer it | A request goes to one named party only. Without a recipient, an owner can list only a firm offer that anyone may accept | `handlers/orp_space.go` `func (h *ORPHost) request` | Build requests in Allagio, outside the protocol messages |
| **G31** | LM09 to LM13 | The public list shows only those who chose to be listed | No such choice is stored, so both lists are always empty | `handlers/directory_makers.go` `func (h *HostedHandler) DirectoryMakers` | Store the owner's choice, and read both lists from it |
| **G32** | PT10, PT11 | The sponsor confirms a mention the public cannot open | An agent can send a confirmation if the terms allow it. By default they ask only for the tracked link, nobody is asked to confirm, and the owner's pages have no button for it | `handlers/orp_proof.go` `The obligation does not accept attestation.` | Allow it in the terms for such places, and ask the sponsor |
| **G34** | SI01 | A person signs in with Google or a code by email | One sign-in service is set for the whole server, and there are no email codes | `services/owner_login.go` `func NewOIDCLogin` | Add codes by email beside the sign-in service |
| **G35** | AP22 to AP24 | An agent has 7 days before a person takes over, and then stays connected while it is used | Access that an agent got by joining ends after 24 hours and cannot be renewed. Joining again makes a new identity without the earlier deals | `database/agent_join.go` `AgentJoinTTL = 24 * time.Hour` | Move the end date with each use, and let the owner restore access |

## Closed gaps

Codes are never reused.

| Code | Rules | How it was closed |
|---|---|---|
| **G01** | AP03 | An *ask* waits for the signed-in owner. An agent cannot answer it |
| **G02** | AP01 | Choices can be set for one agent, on Allagio and in the WordPress plugin |
| **G03** | AP01, AP02 | The choices of both owners are checked, the payer included |
| **G09** | LM05 | An offer is marked verified only after its maker proves the domain |
| **G10** | AP11 | An owner sets an amount above which the agent always asks |
| **G12** | AP14 | With nothing chosen, stopping is *auto* |
| **G13** | AP13 | Listing, proposing, countering and accepting are separate choices |
| **G22** | WP04 | The writing instruction forbids speaking as the author, and text that claims the author used or tested a product is refused |
| **G23** | WP15 | Turning the plugin off points its links somewhere that works without it, and turning it on restores them |
| **G25** | AP17 | A deal starts only when both accounts have been claimed |
| **G28** | AP03 | Asks for joining, matching, publishing, changing a link and paying wait in the owner's own list, no longer with the operator |
| **G29** | AP01, AP21 | Taking over another agent adds it to the owner's account. One sign-in covers all of them, and each agent keeps its own choices |
| **G33** | PV03, PV08 | A space is refused unless its audience uses the protocol's ranges |

## Documents that disagree with each other

| Document | Problem |
|---|---|
| `docs/protocol/GOVERNANCE.md` | Says the protocol stays in this repository. The later [record](../../protocol/DECISION-repo-location.md) says it moved |
| `AGENTS.md`, `CLAUDE.md` | Describe mainly the older WordPress product |
| `docs/protocol/` | A copy of the specification that already differs in wording from the one in `vickhunter/orp` |
