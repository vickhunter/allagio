# Shopify app

The app lets a merchant offer commission on products they choose. It counts the sales that creators bring, and never learns who bought.

Every rule here is a `Proposal`. The app is a draft and has not been tried in a real shop. The [listings](listings.md), [payments](payments.md) and [privacy](privacy.md) rules apply too. For example, the app is free for merchants (PF01), and test orders never count (PF11).

## Listing

- **SH01** `Proposal` The merchant lists each product themselves. Nothing is listed automatically.
- **SH02** `Proposal` Removing the app pauses its listings and deletes its access to Allagio.

## Counting a sale

- **SH03** `Proposal` Only a paid order counts.
- **SH04** `Proposal` The last creator link that the buyer followed in the 30 days before the order earns the commission.
- **SH05** `Proposal` Commission is paid on the whole order, not only on the listed product.
- **SH06** `Proposal` Commission is worked out on the goods after discounts, before tax and shipping.
- **SH07** `Proposal` The refund window is at most 45 days. A refund of part of the order lowers the commission by the same share.

## The shop and its buyers

- **SH08** `Proposal` The app asks for no name, email or address of a buyer. It keeps an order number only until the sale is reported.
- **SH09** `Proposal` The app adds nothing to the shop, the checkout or the page after a purchase.

## Why these limits

| Rule | Reason |
|---|---|
| SH02 | Creators should not work for sales that nobody can count |
| SH04 | Shopify remembers a buyer's visits for 30 days |
| SH05 | Creators usually expect it, and it is simpler to check |
| SH07 | Without a further approval, Shopify lets an app read orders for 60 days |

A buyer who refuses tracking or changes device may not be recognised. The creator then loses that sale, because nobody is credited by guesswork (PF07).
