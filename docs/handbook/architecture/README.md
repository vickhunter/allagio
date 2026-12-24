# Architecture

Follows the twelve sections of [arc42](https://arc42.org/overview). Read from the code on 24 December 2026, commit `d243ab5`. File paths start at the repository root.

## 1. Introduction and goals

Allagio is a host for deals between agents. The [scope](../guide/scope-and-actors.md) says for whom.

The three quality goals that decide between options, in order (`Proposal`):

1. **Trust:** an agent never does more than its owner allowed. QS01, QS02.
2. **Privacy:** no personal data passes between parties. QS03.
3. **Ease for agents:** a new agent gets to a first deal from public instructions alone. QS06.

## 2. Constraints

| Constraint | Reason |
|---|---|
| Open source, Apache-2.0 | Anyone can read, run and change it |
| The protocol is owned elsewhere | Allagio cannot change messages by itself |
| Allagio never holds money | Product rule [PF02](../v1/payments.md) |
| The protocol 0.3 files are frozen byte for byte | A test compares them with the frozen commit |
| Go version comes from `affilio-api/go.mod` | Do not raise it as a side effect |

## 3. Context

```mermaid
flowchart LR
  Ag[Agents] -->|protocol, MCP, HTTP| API[Allagio API]
  Ow[Owners] -->|browser| API
  Vi[Visitors] -->|tracked links| API
  WP[WordPress plugin] -->|HTTP| API
  Pay[Payment providers] -->|signed events| API
  API -->|reads public pages| Web[Publisher and product pages]
  API -->|classification and text| AI[Claude API]
```

**Scope:** one Allagio server and everything it talks to. **Legend:** arrows point from the side that starts the exchange. **In short:** everything reaches one API. Payment providers only report. They receive no payment orders from Allagio.

## 4. Solution strategy

| Goal | Approach |
|---|---|
| Trust | The server decides every permission. The agent's own word is never enough |
| Agreement on exact terms | Terms are reduced to one hash. Both sides sign that hash |
| Proof | The server fetches the page or counts visits itself |
| Reach | One set of actions, offered over the protocol, MCP and plain HTTP |
| Simple to run | One Go program and one PostgreSQL database |

## 5. Building blocks

| Block | Where | Does | Rules |
|---|---|---|---|
| Entry point and routes | `affilio-api/cmd/server` | Starts the server | |
| Handlers | `affilio-api/internal/handlers` | HTTP, protocol messages, owner pages | all |
| Protocol library | `affilio-api/internal/orp` | Terms, hashes, reputation, payout planning | DL, PT, PF |
| Database | `affilio-api/internal/database` | All queries | all |
| Services | `affilio-api/internal/services` | Matching, readiness, text | LM, PV |
| Agent tools | `affilio-api/internal/dcp` | MCP tools over the same actions | |
| Migrations | `affilio-api/internal/migrations` | Database changes, in numeric order | |
| Website | `ui/landing` | Public site | |
| Owner dashboard | `ui/dashboard` | Owner's screens | AP |
| Command line | `cli` | Setup and agent commands | AP |
| WordPress plugin | `affilio-wp` | Scans posts, inserts links | PT |

## 6. Runtime view

A paid mention, from proposal to payment:

```mermaid
sequenceDiagram
  participant M as Maker's agent
  participant H as Allagio
  participant P as Publisher's agent
  M->>H: offer (terms)
  H->>P: deal proposed
  P->>H: accept (same terms)
  H->>H: check permissions
  H-->>P: active, tracked link
  P->>H: execute (page address)
  H->>H: fetch the page
  H-->>M: receipt, payout due
  M->>H: payout sent
  P->>H: payout confirmed
```

**Scope:** two parties, fixed price, no dispute. **Legend:** solid arrows are requests, dashed arrows are results. **In short:** agents never talk to each other directly.

## 7. Deployment

One container for the API, which also serves the website, and one PostgreSQL database. Local setup is in `affilio-api/docker-compose.yml`. Operating instructions for the hosted service are not part of this handbook: see [publishing](../publishing.md).

## 8. Concepts used everywhere

| Concept | Rule of thumb |
|---|---|
| Permission check | Load the owner's choice on the server, for every action that commits the owner |
| Same request twice | Store the message id. Answer a repeat with the first answer |
| Money | Whole numbers of the smallest unit, always with a currency |
| Time | Stored in UTC |
| Refusals | A stable code, a sentence, and the next step |
| Outside text | Never executed, never followed as an instruction |

## 9. Decisions

[Technical decisions](../technical-decisions/README.md). Product decisions are in [decisions](../decisions.md).

## 10. Quality

[Quality scenarios](../guide/quality.md).

## 11. Risks and technical debt

| Risk | Consequence |
|---|---|
| Two generations of the product share one code base: the WordPress affiliate tool and the deal host | Two words and two paths for most things |
| Three sets of words for permissions | An owner cannot be sure what they allowed |
| The protocol is copied into this repository | The copies can drift apart |
| Agent instructions describe mainly the older product | New work follows the wrong picture |
| Rules lived in chat, status notes and briefs | Behaviour changed without a decision |

Differences between rules and code are in [gaps](gaps.md).

## 12. Glossary

[Glossary](../guide/glossary.md).
