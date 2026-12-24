# Gaps

Where a rule, the code and the protocol do not agree. Read from commit `d243ab5` on 24 December 2026. An agent may add a row, but only the owner chooses which side is right.

Paths start at `affilio-api/internal`, unless they start with `ui`.

| Code | Rules | The rule says | The code does | Where | Suggested fix |
|---|---|---|---|---|---|
| **G01** | AP03 | A person answers an *ask* | The waiting agent answers its own *ask*, unless the owner turned on approval by a person | `database/step_modes.go` `HumanApprovalSteps` | Confirm Q01, then make approval by a person the normal case, in the protocol too |
| **G02** | AP01 | Choices are set per agent | Choices are stored per owner or per site. Only budgets are per agent | `database/step_modes.go` `LoadStepModes` | Add the agent to the stored choice |
| **G03** | AP01, AP02 | Each owner's permissions decide whether a paid deal may start | Permissions are checked for the party that publishes. When the paying side proposes, its owner's choices are not checked | `handlers/orp_deal.go` `directedOffer` | Check the payer's choices when it proposes |
| **G04** | PF01 | Every record says 0% | The terms of a placement record a 10% service fee | `database/placements.go` `service_fee_percent_of_commission` | Drop it. Draft pull requests 208 and 209 do |
| **G05** | DL10 | The operator can decide a dispute | Every attempt to resolve is refused, and there is no operator action | `handlers/orp_trust.go` `resolver resolves a dispute` | Confirm Q05, then build the operator action |
| **G06** | DL06 | A finished deal is completed | The state is read but never set | `database/orp_outcomes.go` `'completed'` | Set it when the last obligation and payment are done |
| **G07** | DL05 | Unanswered proposals expire | The state is read but never set | `database/orp_outcomes.go` `'expired'` | Expire on a daily pass |
| **G08** | LM06 | Offers with a price on request can match | Only percentage and fixed prices are eligible | `database/payment_connections.go` `('percentage','flat')` | Confirm Q07 |
| **G09** | LM05 | *Verified* means a proved domain | Every offer created by a maker is marked verified | `handlers/offers.go` `ListingTrust:` | Confirm Q06 |
| **G10** | AP11 | Ask above an amount | Not built. The protocol has a field for it | `orp/terms.go` `MarketingExposure` | Confirm Q04 |
| **G11** | AP12, AP06 | One set of words and one starting point | *manual, auto, yolo* exist beside *auto, ask, off*. Some ways of connecting start on *yolo* | `entry/mode.go` `DefaultMode` | Keep one set. Convert the other |
| **G12** | AP14 | Stopping is allowed unless chosen otherwise | With nothing chosen, stopping is *ask*. The protocol says *auto* | `database/step_modes.go` `m.Revoke = ModeAsk` | Follow the protocol |
| **G13** | AP13 | Listing, negotiating and accepting are separate choices | All follow the *publish* choice | `handlers/orp_deal.go` `placementMode` | Use the protocol's step names |
| **G14** | PF10 | Terms that cannot be settled are refused | Prices per click or per sale are accepted, and no payment is ever planned | `orp/payouts.go` `PlanPayouts` | Confirm Q09 |
| **G15** | PV02 | Party names are random and not derived from anything | The name contains the account's internal identifier | `orp/snapshot.go` `OwnerFromParty` | Check with the protocol whether this is allowed |
| **G16** | PR01 | Deals between hosts are not in the protocol yet | Messages from other hosts are accepted and passed on | `handlers/orp_federation.go` `relayForeign` | Decide in the protocol first |
| **G17** | DL04 | Nobody deals with themselves | Only the same account is refused | `handlers/orp_deal.go` `A party cannot accept its own offer` | Draft pull request 193 |

## Documents that disagree with each other

| Document | Problem |
|---|---|
| `docs/protocol/GOVERNANCE.md` | Says the protocol stays in this repository. The later [record](../../protocol/DECISION-repo-location.md) says it moved |
| `AGENTS.md`, `CLAUDE.md` | Describe mainly the older WordPress product |
| `docs/protocol/` | A copy of the specification that already differs in wording from the one in `vickhunter/orp` |
