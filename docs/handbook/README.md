# Allagio handbook

> **Draft, 24 December 2026.** Only rules marked `Confirmed` are decided. Everything else waits for the owner's review.

This folder says what Allagio does and why. When the code and a `Confirmed` rule disagree, the code is wrong. When the code and any other rule disagree, nobody has decided yet: see [gaps](architecture/gaps.md).

The structure follows the [arc42](https://arc42.org) template for architecture, and Ian Sommerville's *Software Engineering* for requirements: actors, use cases, rules that can be traced to code, and quality scenarios.

## Where each rule comes from

| Tag | Meaning | May code rely on it? |
|---|---|---|
| `Confirmed` | The owner decided it. It has a row in [decisions](decisions.md). | Yes |
| `From code` | The code does this today. Nobody has confirmed it is wanted. | Keep the behaviour, do not extend it |
| `From protocol` | The protocol specification requires it of any host. | Yes, for protocol messages |
| `Proposal` | Inferred by the author of this draft. Neither decided nor necessarily built. | No |

## What is here

| Page | Question it answers |
|---|---|
| [Method](guide/method.md) | How do we apply arc42 and Sommerville? |
| [Scope and actors](guide/scope-and-actors.md) | What is Allagio, for whom, and what is it not? |
| [Glossary](guide/glossary.md) | Which word do we use for each thing? |
| [Product map](guide/product-map.md) | Which modules exist and how do they connect? |
| [Use cases](guide/use-cases.md) | What does each actor do, step by step? |
| [Decision tables](guide/decision-tables.md) | What happens for each combination of conditions? |
| [Quality scenarios](guide/quality.md) | How good must it be, and how do we check? |
| [Permissions](v1/permissions.md) `AP` | What may an agent do alone? |
| [Listings and matching](v1/listings.md) `LM` | What can be listed and who sees it? |
| [Deals](v1/deals.md) `DL` | How does a deal start, change and end? |
| [Placements and proof](v1/proof.md) `PT` | How do we know the work was done? |
| [Payments and fees](v1/payments.md) `PF` | Who owes what, and who moves the money? |
| [Privacy](v1/privacy.md) `PV` | What does each side learn? |
| [Architecture](architecture/README.md) | How is it built? |
| [Rule map](architecture/rule-map.md) | Where is each rule in the code? |
| [Gaps](architecture/gaps.md) | Where do rule, code and protocol disagree? |
| [Decisions](decisions.md) | What did the owner decide, and when? |
| [Technical decisions](technical-decisions/README.md) | Why is it built this way? |
| [Publishing](publishing.md) | What is public, and how are the docs rendered and protected? |
| [Later](later.md) | What do we expect to change? |
| [To confirm](to-confirm.md) | What must the owner decide next? |
| [The protocol](protocol/README.md) `PR` | What belongs to the protocol and not to Allagio? |

## How to change it

1. Change the rule here first, in its own pull request, and add a row to [decisions](decisions.md).
2. Change the code in a second pull request that names the rule code, for example `AP03`.
3. Rule codes are permanent. Never renumber or reuse one. A dropped rule stays, with the tag `Withdrawn`.
4. The pages in `guide/` and `v1/` say *what* happens, in words a user would understand. The *how* goes in `architecture/`.
5. Run `node --test docs/handbook/test/handbook.test.mjs` from the repository root.

Agents also follow [AGENTS.md](AGENTS.md).
