# Shopify app

The app lets a merchant offer commission on products they choose. It counts the sales that creators bring, and never learns who bought.

The first version was tried in a Shopify test store on 28 December 2026, but not in a real shop. The [listings](listings.md), [payments](payments.md) and [privacy](privacy.md) rules apply too. For example, the app is free for merchants (PF01), and test orders never count (PF11).

## Listing

- **SH01** `Recommended` The merchant lists each product themselves. Nothing is listed automatically.
- **SH02** `Recommended` Removing the app pauses its listings and deletes its access to Allagio.
- **SH10** `Recommended` When a shop refuses automated readers, the readiness check (LM02) uses what the app reads from the shop: price, description, privacy policy and terms. The result says that Allagio did not see them on the page.

## Counting a sale

- **SH03** `Recommended` Only a paid order counts.
- **SH04** `Confirmed` The last creator link that the buyer followed in the 30 days before the order earns the commission.
- **SH05** `Confirmed` Commission is paid on the whole order, not only on the listed product.
- **SH06** `Recommended` Commission is worked out on the goods after discounts, before tax and shipping.
- **SH07** `Recommended` The refund window is at most 45 days. A refund of part of the order lowers the commission by the same share.
- **SH11** `Recommended` A creator's link still counts when the buyer already had the shop open.
- **SH12** `Recommended` The shop's own statistics show visits from creators' links as coming from Allagio.

## The shop and its buyers

- **SH08** `Recommended` The app asks for no name, email or address of a buyer. It keeps an order number only until the sale is reported.
- **SH09** `Recommended` The app adds nothing to the shop, the checkout or the page after a purchase.

## Why these limits

| Rule | Reason |
|---|---|
| SH02 | Creators should not work for sales that nobody can count |
| SH04 | Shopify remembers a buyer's visits for 30 days |
| SH10 | Shopify turns away most automated readers on product pages, however good the shop is. The app already reports the shop's sales, so these facts ask for no new trust |
| SH11, SH12 | Shopify adds a click to a visit that is already open, and then forgets the creator. A link marked as a campaign starts a visit of its own, and the mark shows in the shop's statistics |
| SH05 | Creators usually expect it, and it is simpler to check |
| SH07 | Without a further approval, Shopify lets an app read orders for 60 days |

A buyer who refuses tracking or changes device may not be recognised. The creator then loses that sale, because nobody is credited by guesswork (PF07).
