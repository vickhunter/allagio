# Method

Two references give this handbook its shape. This page says how we apply them, so that a new page has an obvious place.

## Requirements, after Sommerville

*Software Engineering*, 9th edition, chapter 4, describes what a requirements document should hold.

| The book's chapter | Here |
|---|---|
| Preface: readers and version history | [README](../README.md), Git history |
| Introduction | [Scope and actors](scope-and-actors.md) |
| Glossary | [Glossary](glossary.md) |
| User requirements | [Use cases](use-cases.md), [quality scenarios](quality.md) |
| System architecture | [Architecture](../architecture/README.md) |
| System requirements | Module pages in `v1/`, [decision tables](decision-tables.md) |
| System models | [Product map](product-map.md) and the diagrams next to the rules |
| System evolution | [Later](../later.md) |

Every rule must pass five checks before the owner confirms it:

1. **Valid:** someone in [actors](scope-and-actors.md) needs it.
2. **Consistent:** it contradicts no other rule.
3. **Complete:** it says what happens when it fails, not only when it works.
4. **Realistic:** we can build it with what we have.
5. **Verifiable:** a test or a person can say whether it holds.

Every rule can be traced: from the decision that made it, to its code, to the place that implements it in the [rule map](../architecture/rule-map.md).

## Architecture, after arc42

[Architecture](../architecture/README.md) uses the twelve sections of the arc42 template. The [arc42 method](https://arc42.org/method/) adds how to work:

- Settle the most important quality goals first. They are at the top of the architecture page.
- Split the system by business area, not by technology. The modules in `v1/` are those areas.
- Write little, and only what someone will use.
- Treat every result as provisional. Review the [gaps](../architecture/gaps.md) after each release.

## Diagrams

Diagrams are text (Mermaid), so a change shows up in review. Each is followed by **Scope**, **Legend** and **In short**.
