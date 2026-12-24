# Gaps

Where a rule, the code and the protocol do not agree. Read from the code on 24 December 2026. The rule wins in every row, unless the owner changes it. An agent may add a row.

Paths start at `affilio-api/internal`, unless they start with `affilio-wp`. G18 to G26 were read, not tested.

| Code | Rules | The rule says | The code does | Where | Suggested fix |
|---|---|---|---|---|---|
| **G01** | AP03 | A person answers an *ask* | The waiting agent answers its own *ask*, unless the owner turned on approval by a person | `database/step_modes.go` `HumanApprovalSteps` | Make a person answer every *ask*. The protocol needs the same change in its next version |
| **G02** | AP01 | Choices are set per agent | Choices are stored per owner or per site. Only budgets are per agent | `database/step_modes.go` `LoadStepModes` | Add the agent to the stored choice (AP19) |
| **G03** | AP01, AP02 | Each owner's permissions decide whether a paid deal may start | Permissions are checked for the party that publishes. When the paying side proposes, its owner's choices are not checked | `handlers/orp_deal.go` `directedOffer` | Check both owners' choices before a deal becomes active (AP18) |
| **G04** | PF01 | Every record says 0% | The terms of a placement record a 10% service fee | `database/placements.go` `service_fee_percent_of_commission` | Drop it |
| **G05** | DL10 | The operator can decide a dispute | Every attempt to resolve is refused, and there is no operator action | `handlers/orp_trust.go` `resolver resolves a dispute` | Build the operator action |
| **G06** | DL06 | A finished deal is completed | The state is read but never set | `database/orp_outcomes.go` `'completed'` | Set it when the last obligation and payment are done |
| **G07** | DL05 | Unanswered proposals expire | The state is read but never set | `database/orp_outcomes.go` `'expired'` | Expire on a daily pass |
| **G08** | LM06 | Offers with a price on request can match | Only percentage and fixed prices are eligible | `database/payment_connections.go` `('percentage','flat')` | Let them match, and mark the price as open |
| **G09** | LM05 | *Verified* means a proved domain | Every offer created by a maker is marked verified | `handlers/offers.go` `ListingTrust:` | Mark an offer verified only after the domain check |
| **G10** | AP11 | Ask above an amount | Not built. The protocol has a field for it | `orp/terms.go` `MarketingExposure` | Build it with the budget |
| **G11** | AP12, AP06 | One set of words and one starting point | *manual, auto, yolo* exist beside *auto, ask, off*. Some ways of connecting start on *yolo* | `entry/mode.go` `DefaultMode` | Keep one set. Convert the other |
| **G12** | AP14 | Stopping is allowed unless chosen otherwise | With nothing chosen, stopping is *ask*. The protocol says *auto* | `database/step_modes.go` `m.Revoke = ModeAsk` | Follow the protocol |
| **G13** | AP13 | Listing, negotiating and accepting are separate choices | All follow the *publish* choice | `handlers/orp_deal.go` `placementMode` | Use the protocol's step names |
| **G14** | PF10 | Terms that cannot be settled are refused | Prices per click or per sale are accepted, and no payment is ever planned | `orp/payouts.go` `PlanPayouts` | Refuse them when they are proposed |
| **G15** | PV02 | Party names are random and not derived from anything | The name contains the account's internal identifier | `orp/snapshot.go` `OwnerFromParty` | Check with the protocol whether this is allowed |
| **G16** | PR01 | Deals between hosts are not in the protocol yet | Messages from other hosts are accepted and passed on | `handlers/orp_federation.go` `relayForeign` | Decide in the protocol first |
| **G17** | DL04 | Nobody deals with themselves | Only the same account is refused | `handlers/orp_deal.go` `A party cannot accept its own offer` | Refuse deals between accounts of the same person |
| **G18** | EX01 | An app slot can be agreed and filled | The slot is an accepted kind of space. Nothing was found that fills it | `orp/suggest.go` `"app.slot": true` | Build the slot first (EX12) |
| **G19** | EX04 | A missed deadline lets the other side pause | The deadline is read and stored. Nothing was found that acts on it. The protocol says the obligation fails | `orp/terms.go` `obj["due"]` | Follow the protocol, then add the pause |
| **G20** | EX11 | A placement is proved when it was seen in place | Without a click target, one visit by a person verifies it | `database/orp_store.go` `target := 1` | Check the page or slot for exchanges |
| **G21** | EX05 | An identifier is added only with the visitor's agreement | Every live tracked link adds one, as the protocol requires (section 10, T3) | `handlers/orp_many.go` `param = "via"` | Needs a change in the protocol: a link that only counts |
| **G22** | WP04 | Never invent an opinion or experience for the author | The writing instruction asks for text that reads as if the author wrote it | `services/ai_generator.go` `reads as if the original article author wrote it` | A change to the instruction, with a check on the text, is written for plugin 0.2.0 and not merged |
| **G23** | WP15 | Links work without the plugin | Inserted links use an address that the plugin itself serves | `affilio-wp/includes/class-affilio-go.php` `local_href` | A change that restores plain links when the plugin is turned off is written for plugin 0.2.0 and not merged |
| **G24** | AP16 | The owner sees starting choices, and link changes start on *ask* | A new site starts with link changes on *auto*. The owner is not shown the choices as one list | `database/step_modes.go` `seedNewSitePublishAsk` | Use the table in the permissions page |
| **G25** | AP17 | No deal is active before a person takes over the account | Two agents nobody has claimed can make a test deal active | `handlers/orp_deal.go` `activateNeedsOwner` | Wait for the claim. Update the walkthrough for agents, which relies on this today |
| **G26** | WP01, WP02 | Only a person publishes a new post, and posts are not generated in bulk | The plugin does not write posts yet. Version 0.2.0, not merged, stops an agent from publishing the drafts it writes, and allows five waiting drafts. An agent with its own publishing rights in WordPress can still publish other posts directly | Plugin 0.2.0, in review | Merge 0.2.0. Advise owners not to give an agent publishing rights in WordPress |

## Documents that disagree with each other

| Document | Problem |
|---|---|
| `docs/protocol/GOVERNANCE.md` | Says the protocol stays in this repository. The later [record](../../protocol/DECISION-repo-location.md) says it moved |
| `AGENTS.md`, `CLAUDE.md` | Describe mainly the older WordPress product |
| `docs/protocol/` | A copy of the specification that already differs in wording from the one in `vickhunter/orp` |
