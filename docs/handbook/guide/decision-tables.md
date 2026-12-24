# Decision tables

Read a table from the top. The first row that fits decides. `any` means the condition does not matter.

## DT01 May the agent take this step? (recommended)

Implements [AP01, AP03, AP04, AP10, AP11, AP18](../v1/permissions.md).

| Owner's choice | Within budget and limits | Result |
|---|---|---|
| never | any | Refused, and the agent is told why |
| ask | any | Waits for the person |
| alone | no | Waits for the person |
| alone | yes | Done, and the owner can see it |

Today an *ask* is answered by the agent unless the owner turned on approval by a person. See [G01](../architecture/gaps.md).

## DT02 May a mention be published? (as built)

Implements [PT03](../v1/proof.md).

| Owner's choice | Site verified | Claims checked against the product page | Result |
|---|---|---|---|
| never | any | any | Refused |
| any other | no | any | Waits |
| ask | yes | any | Waits |
| alone | yes | no | Waits |
| alone | yes | yes | Published |

## DT03 Does this click count? (as built)

Implements [PT06](../v1/proof.md).

| Deal is active | Visitor | Counted |
|---|---|---|
| no | any | No, but the link still opens the page |
| yes | known automated client, or a page preview | No |
| yes | marked as a test | No |
| yes | less than 5 seconds after the last counted click | No, recorded as a repeat |
| yes | anyone else | Yes |

## DT04 What happens to a sale? (as built)

Implements [PF05 and PF06](../v1/payments.md).

| Linked to a click | Looks suspicious | Refunded | Result |
|---|---|---|---|
| no | any | any | Recorded without a publisher. Never guessed |
| yes | yes | any | Commission waits for the operator |
| yes | no | inside the refund window | Commission cancelled |
| yes | no | after the refund window | Commission taken back from later earnings |
| yes | no | no | Commission due when the refund window ends |
