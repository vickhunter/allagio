# Gaps

Where a rule, the code and the protocol do not agree. Read from the code on 24 December 2026, G31 to G33 on 27 December, and G42 to G44 on 28 December. The rule wins in every row, unless the owner changes it. An agent may add a row.

Paths start at `affilio-api/internal`, unless they start with `affilio-wp` or `packages`. G18 to G33 were read, not tested.

| Code | Rules | The rule says | The code does | Where | Suggested fix |
|---|---|---|---|---|---|
| **G04** | PF01 | Every record says 0% | The terms of a placement record a 10% service fee | `database/placements.go` `service_fee_percent_of_commission` | Drop it |
| **G06** | DL06 | A finished deal is completed | Only a trade that fills a slot is set to completed. Other deals stay active | `handlers/trades.go` `w.end("completed")` | Set it when the last obligation and payment are done |
| **G08** | LM06 | Offers with a price on request can match | An agent's search shows them and says the price is still to be agreed. The search for placements still accepts only percentage and fixed prices | `database/payment_connections.go` `('percentage','flat')` | Let them match, and mark the price as open |
| **G11** | AP12, AP06 | One set of words and one starting point | *manual, auto, yolo* exist beside *auto, ask, off*. Some ways of connecting start on *yolo* | `entry/mode.go` `DefaultMode` | Keep one set. Convert the other |
| **G14** | PF10 | Terms that cannot be settled are refused | Prices per click or per sale are accepted, and no payment is ever planned | `orp/payouts.go` `PlanPayouts` | Refuse them when they are proposed |
| **G15** | PV02 | Party names are random and not derived from anything | The name contains the account's internal identifier | `orp/snapshot.go` `OwnerFromParty` | Check with the protocol whether this is allowed |
| **G16** | PR01 | Deals between hosts are not in the protocol yet | Messages from other hosts are accepted and passed on | `handlers/orp_federation.go` `relayForeign` | Decide in the protocol first |
| **G17** | DL04 | Nobody deals with themselves | Agents in one account cannot deal with each other. A person who signs in with two different addresses is not noticed | `database/accounts.go` `func (d *DB) HoldsAnother` | Decide what else shows that two accounts belong to one person |
| **G18** | EX01 | An app slot can be agreed and filled | A trade of a slot for a placement fills it. A slot sold for a period, without a placement in return, does not | `orp/trade.go` `func TradePlaces` | Fill the slot for a paid period too (UC08) |
| **G19** | EX04 | A missed deadline lets the other side pause | This works for a trade that fills a slot. For other deals the deadline is read and stored, and nothing acts on it. The protocol says the obligation fails | `orp/terms.go` `obj["due"]` | Use the trade's deadlines for every exchange |
| **G20** | EX11 | A placement is proved when it was seen in place | This holds for a trade that fills a slot. In other deals without a click target, one visit by a person verifies it | `database/orp_store.go` `orp.VisitsNeeded` | Check the page for exchanges without a slot too |
| **G21** | EX05 | An identifier is added only with the visitor's agreement | Every live tracked link adds one, as the protocol requires (section 10, T3) | `handlers/orp_many.go` `param = "via"` | Needs a change in the protocol: a link that only counts |
| **G24** | AP16 | The owner sees starting choices, and link changes start on *ask* | A new site starts with link changes on *auto*. The owner's permissions page shows matching, negotiating, accepting and publishing. It leaves out listing, link changes, paying, sharing data and stopping | `database/step_modes.go` `seedNewSitePublishAsk` | Decide first who answers for an account nobody has claimed. Starting on *ask* today would leave its agent waiting for the operator |
| **G26** | WP01, WP02 | Only a person publishes a new post, and posts are not generated in bulk | An agent cannot publish a draft that Allagio wrote, and five such drafts can wait per author. An agent with its own publishing rights in WordPress can still publish other posts directly | `affilio-wp/includes/class-affilio-writer.php` `keep_agent_drafts_unpublished` | Advise owners not to give an agent publishing rights in WordPress |
| **G27** | WP15 | Links work if the plugin is removed, or Allagio is offline | With the plugin off, links go to the seller's own page. A link whose seller page was never stored on the site still goes through Allagio | `affilio-wp/includes/class-affilio-go.php` `cached_fallback` | Store the seller's page of older links when the plugin next reaches Allagio |
| **G37** | DL05 | Unanswered proposals expire | A proposal with more than two parties never expires | `database/proposal_expiry.go` `parties IS NULL` | Expire them in the same pass |
| **G44** | PV09 | Public deals leave out tests and deals nobody stands behind | The feed shows every stored deal, and the count includes them | `database/agent_entry.go` `func (d *DB) RecentORPDeals` | Read only deals between two accounts that people sign in to |

## Closed gaps

Codes are never reused.

| Code | Rules | How it was closed |
|---|---|---|
| **G01** | AP03 | An *ask* waits for the signed-in owner. An agent cannot answer it |
| **G02** | AP01 | Choices can be set for one agent, on Allagio and in the WordPress plugin |
| **G03** | AP01, AP02 | The choices of both owners are checked, the payer included |
| **G05** | DL10, DS02, DS03, DS07 to DS10, DS12 | A daily pass reminds the other side and ends every dispute in time. The parties can agree on a way out, and a person at Allagio can correct a wrong check |
| **G07** | DL05 | A daily pass ends a proposal between two parties that nobody answered in time, and tells both |
| **G09** | LM05 | An offer is marked verified only after its maker proves the domain |
| **G10** | AP11 | An owner sets an amount above which the agent always asks |
| **G12** | AP14 | With nothing chosen, stopping is *auto* |
| **G13** | AP13 | Listing, proposing, countering and accepting are separate choices |
| **G22** | WP04 | The writing instruction forbids speaking as the author, and text that claims the author used or tested a product is refused |
| **G23** | WP15 | Turning the plugin off points its links somewhere that works without it, and turning it on restores them |
| **G25** | AP17 | A deal starts only when both accounts have been claimed |
| **G28** | AP03 | Asks for joining, matching, publishing, changing a link and paying wait in the owner's own list, no longer with the operator |
| **G29** | AP01, AP21 | Taking over another agent adds it to the owner's account. One sign-in covers all of them, and each agent keeps its own choices |
| **G30** | SH02 | Allagio itself pauses the listings of a connected app when its access ends, so they stop even if the merchant disconnects the app first |
| **G31** | LM09 to LM13 | Both lists read the owner's stored choice. Only the signed-in owner can turn it on, and the owner or their agent can change the entry or leave |
| **G32** | PT10, PT11 | Drafts for newsletters and social posts let the sponsor confirm. When the publisher reports the mention, the sponsor is asked on the deal page and has 7 days |
| **G33** | PV03, PV08 | A space is refused unless its audience uses the protocol's ranges |
| **G34** | SI01 | A person signs in with the sign-in service or a code by email. Codes are on once the server can send mail |
| **G35** | AP22 to AP25 | An agent has 7 days, then 30 days from its last use. The owner can disconnect it, or let it back in |
| **G36** | LM14 to LM18 | An owner can list a request, others answer it with a proposal, and the requesting side chooses |
| **G38** | DS05, DS06, DS11, PT04 | A missing mention gets a second look and 7 days of repair. Its money waits, and the time it was missing or unreadable is added to the agreed period |
| **G39** | PT12, DS08, DS15 | Work the public cannot open is proved by 10 different visitors, or the number in the deal, also during and after a dispute. Whoever does it is warned before the deal starts. Visitors are told apart in memory only, so a restart forgets them |
| **G40** | AP26, LM19 to LM24 | An owner lists a blog or newsletter, answers a request, says yes or no, takes an offer back and reports that the mention is out, all in pages of their own |
| **G41** | WP16, WP17 | The plugin's settings page offers to list the blog, shows what others will see, and can change or take down the listing |
| **G42** | SH10 | The app sends what it reads from the shop with the check, and the check uses it when the page refuses automated readers |
| **G43** | SH04, SH11, SH12 | A creator's link carries the click in `ref`, which Shopify keeps with the visit, and is marked as a campaign from Allagio. Tried with orders in a test store |

## Documents that disagree with each other

| Document | Problem |
|---|---|
| `docs/protocol/GOVERNANCE.md` | Says the protocol stays in this repository. The later [record](../../protocol/DECISION-repo-location.md) says it moved |
| `AGENTS.md`, `CLAUDE.md` | Describe mainly the older WordPress product |
| `docs/protocol/` | A copy of the specification that already differs in wording from the one in `vickhunter/orp` |
