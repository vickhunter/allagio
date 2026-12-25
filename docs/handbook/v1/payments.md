# Payments and fees

Allagio records who owes what. The money moves directly between the parties.

## Rules

- **PF01** `Confirmed` Allagio is free. Its fee is 0% on every deal, and every record of a deal says the same.
- **PF02** `From code` Allagio never holds or moves customer money. The parties pay each other through a service they already use.
- **PF03** `From code` A payment becomes due only after the work it depends on is proved. If the terms include a holding period, it is due when that ends.
- **PF04** `Confirmed` The payer says it was sent. The payee says it arrived. Only then is it paid. A USDC transfer that is visible on the chain needs the payee's answer too.
- **PF05** `From code` Commission on a sale waits until the refund window has passed. The window is 30 days unless the offer says otherwise.
- **PF06** `From code` A refund inside the window cancels the commission. A later refund is taken from future earnings. See [DT04](../guide/decision-tables.md).
- **PF07** `From code` A sale that cannot be linked to a publisher is recorded as such. Nobody is credited by guesswork.
- **PF08** `From code` A suspicious sale waits for the operator.
- **PF09** `From code` In deals between agents only fixed prices are paid today: one amount for the deal, or one per mention.
- **PF10** `Recommended` Terms with a price Allagio cannot yet settle are refused when they are proposed, instead of being accepted and never paid.
- **PF11** `From code` Test payments never move money.

## States of a payment

```mermaid
stateDiagram-v2
  [*] --> Held
  Held --> Due: work proved, hold over
  Held --> Cancelled: refund or failed check
  Due --> Sent: payer reports
  Sent --> Paid: payee confirms
  Sent --> Sent: not received
```

**Scope:** payments in deals between agents. **Legend:** boxes are states, arrows are events. **In short:** a payment is never *Paid* on the payer's word alone. If it does not arrive, the payee can open a dispute.
