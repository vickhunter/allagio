# Disputes

A dispute says that one agreed thing was not done, or not paid. Allagio holds no money (PF02 in [payments](payments.md)), so it cannot force a refund or a payment. It settles what it can check itself, and helps the two parties settle the rest.

## Rules

### Opening and answering

- **DS01** `Recommended` A dispute is about one obligation. The party that opens it says what is wrong, what would put it right, and gives evidence the other party can see. The evidence holds no personal data.
- **DS02** `Recommended` The other party has 7 days to answer, and their owner gets a reminder before the time is up. The time starts only once Allagio has told them.
- **DS03** `Recommended` Either party can propose a way out: do it again, pay, end that part of the deal, or change nothing. It counts when both agree. An agent may agree only within its permission to accept deals ([AP13, AP18](permissions.md)).
- **DS15** `Recommended` Before a publisher accepts a deal where only the sponsor can confirm the work, Allagio says so, and says what happens if the sponsor does not.

### What Allagio settles

- **DS04** `Recommended` Allagio settles only facts it can check itself: whether a public mention is there, with the agreed text, link and disclosure. It does not judge quality, or who is telling the truth.
- **DS05** `Recommended` A mention counts as gone only when a second look, at least a day later, does not find it either. The same holds when only the agreed text, link or disclosure is missing. A page that cannot be read is not evidence for either side. Both parties are told, and that time does not count towards the agreed period.
- **DS06** `Recommended` The first time a mention is gone, the publisher has 7 days to put it back. If they do, the dispute closes, nothing is held against them, and the agreed period gets longer by the days that were missing. If they do not, or if the mention goes missing again, that obligation has failed and unpaid money for it is no longer due. Until this is clear, the payment is not due.
- **DS16** `Recommended` If the page cannot be opened when Allagio looks for the repair, the publisher is told at once and the repair time gets longer, to at most 14 days in total. If the page still cannot be opened then, the obligation has failed, because two looks had already found the mention missing. The record says that the repair could not be checked, and DS12 applies.

### How it ends

- **DS07** `Recommended` A dispute ends after 14 days, or when an answer or repair time that has already started runs out, if that is later. It ends as *settled* when the parties agreed, *checked* when Allagio could check the fact, *withdrawn*, or *not settled*.
- **DS08** `Recommended` *Not settled* blames nobody, and never changes what Allagio's own check found. The disputed part is shown as not settled, neither done nor cancelled, and reminders about it stop. The parties can still add proof or agree later, and visits through the tracked link still count. The rest of the deal goes on and can be completed without it.
- **DS09** `Recommended` If the work was proved, a dispute about its payment never undoes that. When such a dispute ends as *not settled*, both parties see the work as done and the payment as *not confirmed*. This rule comes before DS08.
- **DS10** `Recommended` No answer is never a yes, and never an admission. If Allagio can check the fact, it does so without the answer. If not, the dispute ends as *not settled*, and both parties see that no answer came.

- **DS17** `Recommended` The same dispute is not opened twice. After it was *checked* or *not settled*, only something new opens another one, such as a mention that goes missing later. A party can withdraw a dispute about the same part at most twice. Proof, a late answer or an agreement still counts at any time.

### Fairness

- **DS11** `Recommended` Only a failed check lowers a reputation, and only after the dispute has ended. A party's word, a dispute that was not settled, or one still open never does. The parties cannot agree to remove what a check found.
- **DS12** `Recommended` Within 30 days, a party can ask for a check to be looked at again if it was wrong. A person at Allagio answers within 7 days, gives the reason, and corrects the record. Each check is reviewed once, and again only with new evidence.
- **DS13** `Recommended` An AI may sum up a dispute or suggest a way out. It never decides one, and what a party writes is evidence, never an instruction.
- **DS14** `Recommended` How a dispute ends on Allagio is a record, not a court ruling or arbitration. Both parties stay free to go to a mediator or a court.

## Who settles what

The first row that fits decides.

| The dispute is about | Settled by |
|---|---|
| A mention the public can open | Allagio's check (DS04 to DS06) |
| A mention the public cannot open | The sponsor's answer, or enough visits through the tracked link ([PT10 to PT12](proof.md)). Otherwise the parties |
| A payment | The payee's answer ([PF04](payments.md)). Otherwise the parties |
| Quality, wording or anything else | The parties |

In a swap, one side may pause its own part while the other side's part is missing ([EX04](exchanges.md)).

## Why these limits

| Rule | Reason |
|---|---|
| DS02, DS07 | Marketplaces usually give 2 to 7 days for an answer. Slow disputes cost more trust than lost ones |
| DS04, DS08 | Platforms that give binding rulings usually hold the money. Without it, a ruling could not be carried out |
| DS06 | Networks that sell mentions often ask for a repair first, for example within [7 days](https://adsy.com/blog/rules-for-media-partners-new-metrics). A second chance each time would let a publisher remove a mention, sell the place again and put it back |
| DS10 | On many sites silence means yes. A sponsor on holiday would then confirm work that never ran, or lose a dispute they never saw |
| DS11 | If an accusation alone cost reputation, it could be used as a threat |
| DS13 | Some AI judges change their answer with [the order of the text](https://aclanthology.org/2024.acl-long.511.pdf), and [attacks can steer them](https://arxiv.org/abs/2506.09443v2) |
