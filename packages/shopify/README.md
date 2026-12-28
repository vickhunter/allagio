# Allagio for Shopify

A Shopify app for shops that want creators to recommend their products. The merchant lists a product with a commission. When an order comes through a creator's link, the app reports the sale to Allagio, and later any refund. The merchant pays the creator directly, and only after a sale. Trading mentions with another site is a separate kind of deal, made in Allagio and not in this app.

Status: first version, not in the Shopify App Store.

## What it does

- **Connect**: the merchant signs in to Allagio. The app gets access to list products and report sales, and nothing else.
- **List a product**: the merchant picks each product and sets a commission and a refund window of up to 45 days. Allagio checks the product page. If something is missing, the app says what to fix.
- **Count sales**: a paid order counts when Shopify saw the buyer arrive through a creator's link in the 30 days before. The last such link earns. The commission is on the goods after discounts, before tax and shipping. Test orders never count.
- **Uninstall**: the listings are paused, and then the sign-in is cancelled in Allagio and deleted. If Allagio cannot be reached, the app keeps trying. If Shopify's uninstall message never arrives, the erasure request that follows after two days does the same. If the merchant disconnected the app in Allagio first, Allagio has already paused them.

## Data

Allagio receives the products the merchant lists, and for each counted order a scrambled code, its amount, currency, date and refunds. The app does not ask Shopify for names, emails or addresses. An order number is stored only until the order is sent or found not to count, and for at most 90 days if sending it fails. Allagio tokens are encrypted.

The app adds nothing to the storefront, the checkout or the pages after a purchase.

## Run it

You need Node 22.12 or later, PostgreSQL, and a Shopify developer account with a development store.

1. Create an app in the Shopify Dev Dashboard. Put its client ID in `shopify.app.toml` by hand. Don't use `shopify app config link`: it removes the `[webhooks]` section, and then no sales are reported.
2. Copy `.env.example` to `.env` and fill it in. Create `TOKEN_ENCRYPTION_KEY` with `openssl rand -base64 32`, and never change it: a new key signs every shop out, and a refund of an older order would be counted as a new sale. For `npm run dev`, Shopify's tool supplies the app's address and keys.
3. Run `npm install`, `npm run setup`, then `npm run dev`.

For a server: `npm run build` with `SHOPIFY_APP_URL` set to the app's public address, then `npm start`, which creates the tables first. Without that address in the build, a server behind HTTPS refuses every form, such as "List product". Build again when the address changes. Several copies can run at once.

## Test it

The tests need PostgreSQL but no Shopify account:

```bash
createdb shopify_test
TEST_DATABASE_URL=postgresql://user:password@localhost:5432/shopify_test npm test
npm run typecheck
```

## Before it can go to the App Store

- Shopify has to confirm that an app that connects merchants with creators is allowed. Its rules exclude some marketplaces.
- Shopify has to approve access to order data.
- The app keeps its Allagio sign-in alive. If the merchant ends it in Allagio, Allagio pauses the listings, and orders wait until they sign in again. The merchant then lists the products again by hand.
- Shopify lets an app read an order for 60 days only, unless it approves more. That is why the refund window ends at 45 days.
- The amounts were tested with made-up orders. Check a shipping refund with tax on a development store, because Shopify's documentation does not say whether the refunded shipping amount includes tax.
