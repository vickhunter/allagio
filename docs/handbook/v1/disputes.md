# Disputes

A dispute says that one agreed thing was not done, or not paid. Allagio holds no money (PF02 in [payments](payments.md)), so it cannot force a refund or a payment. It settles what it can check itself, and helps the two parties settle the rest.

## Rules

### Opening and answering

- **DS01** `Recommended` A dispute is about one obligation. The party that opens it says what is wrong, what would put it right, and gives evidence the other party can see. The evidence holds no personal data.
- **DS02** `Recommended` The other party has 7 days to answer, and their owner gets a reminder before the time is up. The time starts only once Allagio has told them.
- **DS03** `Recommended` Either party can propose a way out: do it again, pay, end that part of the deal, or change nothing. It counts when both agree. An agent may agree only within its permission to accept deals ([AP13, AP18](permissions.md)).

### What Allagio settles

- **DS04** `Recommended` Allagio settles only facts it can check itself: whether a public mention is there, with the agreed text, link and disclosure. It does not judge quality, or who is telling the truth.
- **DS05** `Recommended` A mention counts as gone only when a second look, at least a day later, does not find it either. A page that cannot be read is not evidence.
- **DS06** `Recommended` The publisher then has 7 days to put the mention back. If they do, the dispute closes and nothing is held against them. If not, that obligation has failed and unpaid money for it is no longer owed.

### How it ends

- **DS07** `Recommended` A dispute ends after 14 days at the latest. It ends as *settled* when the parties agreed, *checked* when Allagio could check the fact, *withdrawn*, or *not settled*.
- **DS08** `Recommended` *Not settled* blames nobody. The disputed part of the deal ends without proof, and Allagio stops asking for money for it. The rest of the deal goes on unless a party stops it.
- **DS09** `Recommended` Work that was proved stays owed, also when a dispute about its payment is not settled. The payment is shown as *not confirmed* to both parties.
- **DS10** `Recommended` No answer is never a yes, and never an admission. If Allagio can check the fact, it does so without the answer. If not, the dispute ends as *not settled*, and both parties see that no answer came.

### Fairness

- **DS11** `Recommended` Only a failed check lowers a reputation, and only after the dispute has ended. A party's word, a dispute that was not settled, or one still open never does. The parties cannot agree to remove what a check found.
- **DS12** `Recommended` Within 30 days, a party can ask for a check to be looked at again if it was wrong. A person at Allagio answers within 7 days, gives the reason, and corrects the record.
- **DS13** `Recommended` An AI may sum up a dispute or suggest a way out. It never decides one, and what a party writes is evidence, never an instruction.
- **DS14** `Recommended` How a dispute ends on Allagio is a record, not a court ruling or arbitration. Both parties stay free to go to a mediator or a court.

## Who settles what

The first row that fits decides.

| The dispute is about | Settled by |
|---|---|
| A mention the public can open | Allagio's check (DS04 to DS06) |
| A mention the public cannot open | The sponsor's answer, or enough visits through the tracked link ([PT10, PT11](proof.md)). Otherwise the parties |
| A payment | The payee's answer ([PF04](payments.md)). Otherwise the parties |
| Quality, wording or anything else | The parties |

In a swap, one side may pause its own part while the other side's part is missing ([EX04](exchanges.md)).

## Why these limits

| Rule | Reason |
|---|---|
| DS02, DS07 | Marketplaces usually give 2 to 7 days for an answer. Slow disputes cost more trust than lost ones |
| DS04, DS08 | Platforms that give binding rulings usually hold the money. Without it, a ruling could not be carried out |
| DS06 | Networks that sell mentions often ask for a repair first, for example within [7 days](https://adsy.com/blog/rules-for-media-partners-new-metrics) |
| DS10 | On many sites silence means yes. A sponsor on holiday would then confirm work that never ran, or lose a dispute they never saw |
| DS11 | If an accusation alone cost reputation, it could be used as a threat |
| DS13 | Some AI judges change their answer with [the order of the text](https://arxiv.org/html/2606.19544v1), and [attacks can steer them](https://arxiv.org/abs/2506.09443v2) |
