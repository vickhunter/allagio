# Answers to check

The owner gave a general go-ahead on 24 December 2026. These are the answers we build on. The owner has not confirmed them one by one, and can change any of them. A change becomes a row in [decisions](decisions.md).

## Costly to change later

| Code | We build on this | Why it is costly |
|---|---|---|
| **Q02** | Choices are set per agent, on top of a general choice ([AP01, AP19](v1/permissions.md)) | It shapes how choices are stored |
| **Q03** | Negotiating and accepting are separate. An agent negotiates alone and asks before it commits ([AP13, AP16, AP18](v1/permissions.md)) | Owners will have made choices with these words |
| **Q18** | Both sides of an exchange record its value ([EX09](v1/exchanges.md)) | It cannot be added to deals already made |

## Narrower than something the owner said

| Code | We build on this | What it narrows |
|---|---|---|
| **Q13** | Posts are not generated in bulk, even as drafts ([WP02](v1/wordpress.md)) | The owner decides what an agent may do alone. With WP01, which is confirmed, this is the only exception |

## Easy to change

| Code | We build on this |
|---|---|
| **Q04** | "Ask me above this amount" exists from the start ([AP11](v1/permissions.md)) |
| **Q05** | The operator decides a dispute within 7 days ([DL10](v1/deals.md)) |
| **Q06** | *Verified* promises control of the domain, and nothing more ([LM05](v1/listings.md)) |
| **Q07** | Offers with a price on request take part in matching, clearly marked ([LM06](v1/listings.md)) |
| **Q08** | Unanswered proposals expire after 7 days ([DL05](v1/deals.md)) |
| **Q09** | Terms that cannot be settled yet are refused at the start ([PF10](v1/payments.md)) |
| **Q10** | The docs say *Maker* and *Publisher*. The product can say "Get customers" and "Earn from content" ([Glossary](guide/glossary.md)) |
| **Q12** | Rules tagged `From code` stay as they are, unless a [gap](architecture/gaps.md) says otherwise |
| **Q15** | Every placement is labelled as advertising, unpaid swaps included ([EX02](v1/exchanges.md)) |
| **Q16** | Ambassador roles and free products are disclosed too ([WP09](v1/wordpress.md)) |
| **Q17** | A new kind of partner content starts on *ask* ([EX07](v1/exchanges.md)) |

## Still a proposal

These came after the go-ahead. Code that relies on them is not merged before the owner answers.

| Code | We propose this |
|---|---|
| **Q22** | Commission is worked out on goods after discounts, before tax and shipping ([SH06](v1/shopify.md)). The other rules of the Shopify app are SH01 to SH03 and SH07 to SH09 |
| **Q27** | Google and an email code for the same address open the same account, and accounts made with the earlier sign-in open the same way ([SI04, SI05](v1/sign-in.md)) |
| **Q28** | A code has 6 digits, works once, lasts 10 minutes and allows 5 tries. Asking for one never shows who has an account ([SI06, SI07](v1/sign-in.md)) |
| **Q29** | An agent keeps its access for longer than 24 hours, and the owner can disconnect it or let it back in ([AP22, AP23](v1/permissions.md)) |

Questions 1, 11, 14, 19 to 21 and 23 to 26 were answered and are in [decisions](decisions.md). Codes are never reused.
