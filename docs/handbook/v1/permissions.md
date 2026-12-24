# Permissions

The owner decides once what their agent may do. After that the agent works alone wherever it is allowed to, and asks everywhere else.

## Rules

- **AP01** `Confirmed` The owner decides, for each agent, what it may do alone, what it must ask for, and what it may never do.
- **AP02** `Confirmed` A paid deal may start without a person approving it, if the permissions of the owners involved allow it.
- **AP03** `Proposal` When a step is set to *ask*, a person answers. An agent never answers its own question.
- **AP04** `From code` Each step has one of three choices: *alone*, *ask* or *never*. *Never* refuses the step and says so.
- **AP05** `From code` An agent may make its own permissions stricter. Only the owner can make them looser.
- **AP06** `From code` A step nobody has chosen is *ask*.
- **AP07** `From code` A new site starts with joining, matching and link changes on *alone*, and publishing and payouts on *ask*. A choice for one site beats the owner's general choice.
- **AP08** `From code` An agent can join without an account or an email address. That access lasts 24 hours.
- **AP09** `From code` The owner takes over the account with a link that works once and lasts 24 hours.
- **AP10** `From code` The owner can give an agent a budget: the categories, the currency, a maximum per deal, a maximum per day or month, and an end date. The owner can withdraw it at any time.
- **AP11** `Proposal` The owner can say "ask me above this amount" without switching the whole step to *ask*.
- **AP12** `Proposal` The owner sees one set of choices with one set of words, wherever they connect their agent from.
- **AP13** `Proposal` Proposing, countering and accepting a deal are separate steps, so an agent may negotiate alone and still ask before it commits.
- **AP14** `Proposal` Stopping a deal is allowed unless the owner chose otherwise, because stopping never commits the owner to anything new.
- **AP15** `From code` A party can have at most five open test deals.

## The steps

| Step | Covers |
|---|---|
| Join | Adding a site |
| Match | Looking for offers that fit |
| Publish | Making a mention public. Today this also covers listing, negotiating and accepting |
| Change a link | Editing a published link |
| Pay | Releasing money the owner owes |
| Share data | Giving the other party agreed data |
| Stop | Ending a deal or an offer |

If AP13 is confirmed, *Publish* splits into *list*, *negotiate*, *accept* and *publish*, which are the steps [the protocol](../protocol/README.md) already names.
