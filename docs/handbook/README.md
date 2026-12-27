# Allagio handbook

> **Version of 27 December 2026.** On 24 December the owner gave a general go-ahead to build from these rules, and on 27 December extended it to later recommendations. Only rules marked `Confirmed` were decided one by one.

This folder says what Allagio does and why. When the code disagrees with a `Confirmed` or `Recommended` rule, change the code. The known differences are in [gaps](architecture/gaps.md).

The structure follows the [arc42](https://arc42.org) template for architecture, and Ian Sommerville's *Software Engineering* for requirements: actors, use cases, rules that can be traced to code, and quality scenarios.

## Where each rule comes from

| Tag | Meaning | May code rely on it? |
|---|---|---|
| `Confirmed` | The owner decided this rule. It has a row in [decisions](decisions.md) | Yes |
| `Recommended` | Written by the author of this handbook. Covered by the owner's general go-ahead of 24 and 27 December 2026, not confirmed one by one | Yes. The owner may still change it |
| `From code` | The code does this today, and no gap says otherwise | Yes. Keep the behaviour |
| `From protocol` | The protocol specification requires it of any host | Yes |
| `Proposal` | An idea that is not recommended yet, or that the go-ahead does not cover | No |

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
| [Signing in](v1/sign-in.md) `SI` | How does a person get into their account? |
| [Permissions](v1/permissions.md) `AP` | What may an agent do alone? |
| [Listings and matching](v1/listings.md) `LM` | What can be listed and who sees it? |
| [Deals](v1/deals.md) `DL` | How does a deal start, change and end? |
| [Disputes](v1/disputes.md) `DS` | What happens when the parties disagree? |
| [Placements and proof](v1/proof.md) `PT` | How do we know the work was done? |
| [Payments and fees](v1/payments.md) `PF` | Who owes what, and who moves the money? |
| [Exchanges](v1/exchanges.md) `EX` | What can people trade without money? |
| [WordPress plugin](v1/wordpress.md) `WP` | What may the plugin write, insert and send? |
| [Shopify app](v1/shopify.md) `SH` | What may the app list, count and learn? |
| [Newsletters](v1/newsletters.md) `NL` | How does a mention get into a Ghost post? |
| [Privacy](v1/privacy.md) `PV` | What does each side learn? |
| [Architecture](architecture/README.md) | How is it built? |
| [Rule map](architecture/rule-map.md) | Where is each rule in the code? |
| [Gaps](architecture/gaps.md) | Where do rule, code and protocol disagree? |
| [Decisions](decisions.md) | What did the owner decide, and when? |
| [Technical decisions](technical-decisions/README.md) | Why is it built this way? |
| [Publishing](publishing.md) | What is public, and how are the docs rendered and protected? |
| [Later](later.md) | What do we expect to change? |
| [Answers to check](to-confirm.md) | Which recommended answers are we building on, and which would be costly to change? |
| [The protocol](protocol/README.md) `PR` | What belongs to the protocol and not to Allagio? |

## How to change it

1. Change the rule here first, in its own pull request, and add a row to [decisions](decisions.md).
2. Change the code in a second pull request that names the rule code, for example `AP03`.
3. Rule codes are permanent. Never renumber or reuse one. A dropped rule stays, with the tag `Withdrawn`.
4. The pages in `guide/` and `v1/` say *what* happens, in words a user would understand. The *how* goes in `architecture/`.
5. Run `node --test docs/handbook/test/handbook.test.mjs` from the repository root.

Agents also follow [AGENTS.md](AGENTS.md).
