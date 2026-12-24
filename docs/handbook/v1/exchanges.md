# Exchanges

A deal does not need money. Two owners can trade what they have: a place in an app, a mention in an article, a line in a newsletter, credit for a service.

## Rules

- **EX01** `Confirmed` A deal can be any exchange, not only a purchase. Each side gives something, and any combination of things is possible.
- **EX02** `Recommended` Every placement is labelled as advertising, also when no money changes hands. Nobody can remove the label.
- **EX03** `Confirmed` Deals trade placements, not visits, because visits are easy to fake.
- **EX04** `Recommended` Each side of an exchange has a deadline. If one side is missing after its deadline, the other may pause its own.
- **EX05** `Recommended` A slot in an app sets no cookies and reads no order, email or visitor data. A visit gets an identifier only if the site says that the visitor agreed.
- **EX06** `Recommended` The owner can empty a slot at once, whatever the deal says. The deal then follows the rules for stopping or for a missed deadline.
- **EX07** `Recommended` A kind of partner content that is new to an owner starts on *ask*. The owner may loosen it ([AP02](permissions.md)).
- **EX08** `Recommended` No partner offer is a trial that turns into a paid plan, and no card data is passed on.
- **EX09** `Recommended` Both sides record the value they agreed for what they trade, because either may need it for tax.
- **EX10** `Recommended` A slot shows one partner at a time.
- **EX11** `Recommended` A placement in an exchange is proved when Allagio has seen it in place, not by a single visit.
- **EX12** `Confirmed` The first exchange Allagio builds is an app slot for an article mention.
- **EX13** `Recommended` No deal promises a position in search results.

## A slot

A **slot** is a labelled space that an owner's agent adds once to an app or a site. After that, each deal fills it. Changing the partner needs a new deal, not a new installation.

```mermaid
flowchart LR
  A[App owner's slot] -->|shows| B[Blogger's work]
  C[Blogger's article] -->|mentions| D[The app]
  E[One deal] --- A
  E --- C
```

**Scope:** an exchange of an app slot for an article mention. **Legend:** arrows show what each side gives; plain lines show what the deal covers. **In short:** both sides are checked, and each can pause if the other does not deliver.

## Not planned

| Idea | Why |
|---|---|
| Open traffic exchange, where anyone sends visits to anyone | Visits are easy to fake, and large platforms ban it |
| Credits that work across the whole network | People collect them instead of making good deals |
| Exchanging links to rise in search results | Search engines treat it as spam |
