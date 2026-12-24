# Gaps

Where a rule, the code and the protocol do not agree. Read from the code on 24 December 2026. The rule wins in every row, unless the owner changes it. An agent may add a row.

Paths start at `affilio-api/internal`, unless they start with `affilio-wp`. G18 to G29 were read, not tested.

| Code | Rules | The rule says | The code does | Where | Suggested fix |
|---|---|---|---|---|---|
| **G02** | AP01 | Choices are set per agent | On Allagio, choices can be set for one agent. The WordPress plugin still keeps one set of choices for all agents | `affilio-wp/includes/class-affilio-changes.php` `PERMISSIONS_OPTION` | Read the agent's own choices in the plugin |
| **G04** | PF01 | Every record says 0% | The terms of a placement record a 10% service fee | `database/placements.go` `service_fee_percent_of_commission` | Drop it |
| **G05** | DL10 | The operator can decide a dispute | Every attempt to resolve is refused, and there is no operator action | `handlers/orp_trust.go` `resolver resolves a dispute` | Build the operator action |
| **G06** | DL06 | A finished deal is completed | Only a trade that fills a slot is set to completed. Other deals stay active | `handlers/trades.go` `w.end("completed")` | Set it when the last obligation and payment are done |
| **G07** | DL05 | Unanswered proposals expire | The state is read but never set | `database/orp_outcomes.go` `'expired'` | Expire on a daily pass |
| **G08** | LM06 | Offers with a price on request can match | Only percentage and fixed prices are eligible | `database/payment_connections.go` `('percentage','flat')` | Let them match, and mark the price as open |
| **G11** | AP12, AP06 | One set of words and one starting point | *manual, auto, yolo* exist beside *auto, ask, off*. Some ways of connecting start on *yolo* | `entry/mode.go` `DefaultMode` | Keep one set. Convert the other |
| **G14** | PF10 | Terms that cannot be settled are refused | Prices per click or per sale are accepted, and no payment is ever planned | `orp/payouts.go` `PlanPayouts` | Refuse them when they are proposed |
| **G15** | PV02 | Party names are random and not derived from anything | The name contains the account's internal identifier | `orp/snapshot.go` `OwnerFromParty` | Check with the protocol whether this is allowed |
| **G16** | PR01 | Deals between hosts are not in the protocol yet | Messages from other hosts are accepted and passed on | `handlers/orp_federation.go` `relayForeign` | Decide in the protocol first |
| **G17** | DL04 | Nobody deals with themselves | Only the same account is refused | `handlers/orp_deal.go` `A party cannot accept its own offer` | Refuse deals between accounts of the same person |
| **G18** | EX01 | An app slot can be agreed and filled | A trade of a slot for a placement fills it. A slot sold for a period, without a placement in return, does not | `orp/trade.go` `func TradePlaces` | Fill the slot for a paid period too (UC08) |
| **G19** | EX04 | A missed deadline lets the other side pause | This works for a trade that fills a slot. For other deals the deadline is read and stored, and nothing acts on it. The protocol says the obligation fails | `orp/terms.go` `obj["due"]` | Use the trade's deadlines for every exchange |
| **G20** | EX11 | A placement is proved when it was seen in place | This holds for a trade that fills a slot. In other deals without a click target, one visit by a person verifies it | `database/orp_store.go` `target := 1` | Check the page for exchanges without a slot too |
| **G21** | EX05 | An identifier is added only with the visitor's agreement | Every live tracked link adds one, as the protocol requires (section 10, T3) | `handlers/orp_many.go` `param = "via"` | Needs a change in the protocol: a link that only counts |
| **G24** | AP16 | The owner sees starting choices, and link changes start on *ask* | A new site starts with link changes on *auto*. The owner's permissions page shows matching, negotiating, accepting and publishing. It leaves out listing, link changes, paying, sharing data and stopping | `database/step_modes.go` `seedNewSitePublishAsk` | Close G28 first. Starting on *ask* today would leave an agent that joins a campaign waiting for the operator |
| **G26** | WP01, WP02 | Only a person publishes a new post, and posts are not generated in bulk | An agent cannot publish a draft that Allagio wrote, and five such drafts can wait per author. An agent with its own publishing rights in WordPress can still publish other posts directly | `affilio-wp/includes/class-affilio-writer.php` `keep_agent_drafts_unpublished` | Advise owners not to give an agent publishing rights in WordPress |
| **G27** | WP15 | Links work if the plugin is removed, or Allagio is offline | Turning the plugin off points its links at Allagio. They then stop working if Allagio is offline too | `affilio-wp/includes/class-affilio-portability.php` `release_links` | Point them at the seller's own page instead |
| **G28** | AP03 | The owner answers an *ask* | Deals follow this. For joining, matching, publishing through `/v1/placements`, changing a link and paying, the *ask* waits for Allagio's operator instead | `handlers/step_modes.go` `Ask is stored on the operator queue` | Show these in the owner's own list of approvals |
| **G29** | AP01, AP21 | An owner can have several agents, each with its own choices | A sign-in holds one account. Taking over a second agent, or an agent whose site or maker would replace the owner's, is refused and changes nothing, so that agent cannot start deals | `database/identity.go` `func (d *DB) ClaimParty` | Add the agent to the owner's account |

## Closed gaps

Codes are never reused.

| Code | Rules | How it was closed |
|---|---|---|
| **G01** | AP03 | An *ask* waits for the signed-in owner. An agent cannot answer it |
| **G03** | AP01, AP02 | The choices of both owners are checked, the payer included |
| **G09** | LM05 | An offer is marked verified only after its maker proves the domain |
| **G10** | AP11 | An owner sets an amount above which the agent always asks |
| **G12** | AP14 | With nothing chosen, stopping is *auto* |
| **G13** | AP13 | Listing, proposing, countering and accepting are separate choices |
| **G22** | WP04 | The writing instruction forbids speaking as the author, and text that claims the author used or tested a product is refused |
| **G23** | WP15 | Turning the plugin off points its links at Allagio, and turning it on restores them. What is left is G27 |
| **G25** | AP17 | A deal starts only when both accounts have been claimed |

## Documents that disagree with each other

| Document | Problem |
|---|---|
| `docs/protocol/GOVERNANCE.md` | Says the protocol stays in this repository. The later [record](../../protocol/DECISION-repo-location.md) says it moved |
| `AGENTS.md`, `CLAUDE.md` | Describe mainly the older WordPress product |
| `docs/protocol/` | A copy of the specification that already differs in wording from the one in `vickhunter/orp` |
