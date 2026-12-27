# Product map

```mermaid
flowchart LR
  S[Signing in SI] --> P
  P[Permissions AP] --> D[Deals DL]
  L[Listings and matching LM] --> D
  D --> W[Placements and proof PT]
  W --> M[Payments PF]
  D --> DS[Disputes DS]
  W --> DS
  D --> V[Privacy PV]
  W --> V
  X[Exchanges EX] --> D
  WP[WordPress plugin WP] --> W
  NL[Newsletters NL] --> W
  SH[Shopify app SH] --> L
  SH --> M
```

**Scope:** the modules of Allagio, not its servers. **Legend:** an arrow means "is needed by". Privacy limits what deals and proof may show.

| Module | In short |
|---|---|
| [Signing in](../v1/sign-in.md) | How a person gets into their account |
| [Permissions](../v1/permissions.md) | What the agent may do alone, must ask for, or may never do |
| [Listings and matching](../v1/listings.md) | What is on offer, and which offers fit a piece of content |
| [Deals](../v1/deals.md) | From proposal to end, including stops |
| [Disputes](../v1/disputes.md) | What Allagio checks, what the parties settle, and when it ends |
| [Placements and proof](../v1/proof.md) | The mention, its disclosure, its link, and the checks |
| [Payments](../v1/payments.md) | What is owed, held, sent and confirmed |
| [Exchanges](../v1/exchanges.md) | Deals where both sides give something other than money |
| [WordPress plugin](../v1/wordpress.md) | Writing help, suggestions and insertions on a blog |
| [Newsletters](../v1/newsletters.md) | Approved mentions in a Ghost post |
| [Shopify app](../v1/shopify.md) | Offers from a shop, and the sales that creators bring |
| [Privacy](../v1/privacy.md) | What the other side and the public can see |

## Life of a deal

```mermaid
stateDiagram-v2
  [*] --> Proposed
  Proposed --> Proposed: counter
  Proposed --> Awaiting: accepted
  Proposed --> Declined
  Awaiting --> Active: approved
  Awaiting --> Declined
  Proposed --> Expired
  Awaiting --> Expired
  Active --> Disputed
  Disputed --> Active: ended
  Disputed --> Stopped: ended, nothing left to do
  Proposed --> Stopped
  Awaiting --> Stopped
  Active --> Stopped
  Active --> Completed
```

**Scope:** a deal between two parties, as the protocol describes it. **Legend:** boxes are states, arrows are events. **In short:** Allagio today reaches *Completed* only for a trade that fills a slot, and leaves a dispute only when it is withdrawn. See [G05 and G06](../architecture/gaps.md).
