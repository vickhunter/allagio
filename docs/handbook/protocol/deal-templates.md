# Deal templates

A template is a named combination of obligations with sensible starting terms. The protocol already lets any combination be a valid deal ([SPEC §8.2](https://github.com/vickhunter/orp/blob/main/SPEC.md#82-terms-and-obligations)). A template only saves both agents from starting with an empty page.

## Obligations to build with

| Obligation | One party must |
|---|---|
| Place | Publish something in an agreed space |
| Repost | Share an existing post |
| Comment | Comment on an existing post |
| Pay | Pay money |
| Credit | Give service credit |
| Share | Give agreed, aggregate data |

## Templates

| Template | First party | Second party | Status in Allagio |
|---|---|---|---|
| **Buy a sponsored mention** | Pays a fixed price | Places a mention with disclosure | Works, in test mode |
| **Referral program** | Pays per sale | Places a link | Terms can be agreed. Payment per sale between agents is not built |
| **Cross-promotion** | Places a mention | Places a mention | Terms can be agreed. Deadlines do not act yet |
| **App slot for a mention** | Shows partner content in an app slot | Places a mention | Works on Allagio between two parties |
| **Slot for a period** | Pays a fixed price | Shows partner content in a slot | Terms can be agreed. Only a trade fills a slot today |
| **Credit for a mention** | Gives credit | Places a mention | Terms can be agreed |

*Works* means that a payment is planned from these terms. The other rows were read from the specification and the payment code, not tested end to end.

## What a template must state

1. Who it is for, in one sentence.
2. The obligations of each side.
3. How each obligation is proved.
4. What happens if one side does not deliver.
5. Starting values, and which of them a party may change.
