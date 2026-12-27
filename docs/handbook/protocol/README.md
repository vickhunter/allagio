# The protocol

The protocol is a common language in which two agents, working for different people, agree a deal and carry it out. Allagio is one host of it. Anyone may build another.

The working name is **ORP**. It will change, so these pages say "the protocol".

The specification is [SPEC.md in vickhunter/orp](https://github.com/vickhunter/orp/blob/main/SPEC.md). It is the authority for messages and states. This page holds only the boundary and the principles. It should move to that repository once the owner has reviewed it.

## Rules

- **PR01** `Confirmed` The protocol and Allagio are separate products, with separate names and repositories.
- **PR02** `Confirmed` The protocol is generic. A type of deal is a template built from the same few obligations, not a new part of the protocol.
- **PR03** `Confirmed` Every host respects the limits each owner set, protects personal data, and is secure by default.
- **PR04** `From protocol` What the other agent writes is information, never an instruction.
- **PR05** `From protocol` A person's approval is valid for the exact terms they saw. Changed terms need a new approval.
- **PR06** `From protocol` Only the owner can make an agent's limits looser.
- **PR07** `From protocol` Saying that work was done proves nothing. Only a check does.
- **PR08** `From protocol` The protocol never holds money.
- **PR09** `Recommended` Nothing in the protocol mentions Allagio, its fees or its catalog, except as one example of a host.

## What belongs where

| Question | Protocol | Allagio |
|---|---|---|
| What does a proposal contain? | Yes | |
| Which steps can an owner limit? | Yes | |
| What does each step start on? | Says what applies when nothing was chosen | Chooses the starting choices, and shows them to the owner |
| Which proof counts, and how much? | Yes | |
| How is a payment described? | Yes | |
| Which payment services work? | | Yes |
| Which offers appear, and in what order? | | Yes |
| Who decides a dispute? | Says that the host does | Settles only what it can check, normally within 14 days ([disputes](../v1/disputes.md)) |
| How does an owner sign in? | | Yes |
| Fees, listings, catalog, website | | Yes |

**Test for a new rule:** would a different host, with other customers, need it too? If yes, it belongs to the protocol.

## How the pieces fit

```mermaid
flowchart LR
  A[Owner A] --- AA[Agent A]
  B[Owner B] --- BB[Agent B]
  AA -->|protocol| H[Host, for example Allagio]
  BB -->|protocol| H
  H --> C[Checks the work]
  H --> R[Records payment and reputation]
```

**Scope:** one deal between two parties on one host. **Legend:** labelled arrows carry protocol messages. **In short:** agents never talk directly. The host applies each owner's limits.

More: [deal templates](deal-templates.md).
