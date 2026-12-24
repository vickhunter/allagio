# 0003 Where the handbook lives

- **Status:** Accepted
- **Date:** 2026-12-24
- **Decided by:** Victor
- **Rules:** none

## Context
Allagio's code is in two repositories, and the protocol is in a third. The rules need one home that agents find and trust.

## Decision
The handbook stays in the `allagio` repository, in `docs/handbook`. Protocol pages move to the protocol's own repository after review.

## Alternatives

| Option | Why it lost |
|---|---|
| A separate public repository | It keeps rule changes and code changes apart, but agents must read one more repository |
| A wiki | Changes are not reviewed, and nothing can be checked automatically |
| A private repository | Allagio is open source. Contributors need the rules |

## Consequences
Agents find the rules next to the code, and one check can compare the two. A rule and its code can now change in the same pull request, so [the agent rules](../AGENTS.md) ask for separate ones, and [publishing](../publishing.md) proposes that the owner reviews every change here. The plugin repository links here instead of keeping its own copy. If rules start to change together with code without a decision, this was the wrong choice.
