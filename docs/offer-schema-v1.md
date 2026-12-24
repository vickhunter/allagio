# Allagio public offer v1

An offer is a listed product and the terms a publisher can earn commission under.
Fetch the [public feed](https://allagio.dev/v1/offers) without authentication.
Validate **each element of `offers`** against the [v1 JSON Schema](https://allagio.dev/schemas/offer/v1/offer.schema.json).
The same object appears under `offer` in `GET /v1/offers/{id}`.
Discover both URLs in [Allagio discovery](https://allagio.dev/.well-known/allagio.json)
under `docs.offer_feed` and `docs.offer_schema`.

An empty page has `offers: []`. To continue, pass a non-null `next_cursor` as
`cursor` with the same filters. The default page size is 50. The optional
`related_offers` array contains review suggestions with an extra `reason`.

## Fields

All fields are required except `placement_history`. A question mark on a type allows
JSON null. Text fields such as `terms` and `maker_name` can be empty.

| Field | Type | Meaning |
| --- | --- | --- |
| `offer_id` | string | UUID for detail lookup and matching |
| `maker_name` | string | Maker's display name |
| `product_name` | string | Listed product |
| `product_tagline` | string | Short product description |
| `website_url` | string | Product website |
| `primary_category` | string | Product's original category |
| `category` | string? | Catalog taxonomy slug |
| `keywords` | string[] | Product search terms |
| `tags` | string[] | Product topic labels |
| `commission_type` | string | Commission model, e.g. percentage, recurring or flat |
| `commission_value` | number | Numeric rate or amount for that model |
| `commission_currency` | string | Publisher commission currency |
| `cookie_duration_days` | integer | Attribution window in days |
| `refund_window_days` | integer | Refund window in days |
| `terms` | string | Publisher conditions |
| `listing_trust` | string | Listing tier. `verified`: the maker proved it controls the listing domain. `joined`: an affiliate link is on file. `unverified`: public program information, or a maker listing without domain proof |
| `last_checked` | string | UTC listing check date (YYYY-MM-DD) or empty |
| `source_url` | string | Listing source |
| `commission_text` | string | Quoted commission terms |
| `commission_source` | string | Source for those terms |
| `apply_url` | string | Public application link with tracking parameters removed, or empty |
| `product` | object | Buyer information |
| `product.summary` | string | Maker's description for buyers |
| `product.audience_tags` | string[] | Intended customers |
| `product.product_url` | string | Same website as `website_url` |
| `product.buyer_terms_url` | string? | Terms for customers |
| `product.pricing` | object | Buyer price |
| `product.pricing.kind` | string | `free`, `fixed`, `from`, `quote` or `unknown` |
| `product.pricing.amount_minor` | integer? | Price in minor currency units |
| `product.pricing.currency` | string? | Three-letter buyer currency |
| `product.pricing.billing_period` | string? | Interval the price covers |
| `product.pricing.source_url` | string? | Pricing source or product pricing page |
| `product.pricing.checked_at` | string? | RFC 3339 price check time |
| `placement_history` | object | Present only for positive verified activity |
| `placement_history.verified_placements_90d` | integer | Host-verified placements in the rolling window |
| `placement_history.last_verified_at` | string | Latest verification time in RFC 3339 |
| `placement_history.window_days` | integer | Window length of 90 days |

## MCP mapping

`find_opportunities` returns up to five eligible, scored matches in
`opportunities`. Join by `offer_id` or fetch the detail URL for the full object.

* Shared names are `offer_id`, `product_name`, `commission_type`, `commission_value`,
  `refund_window_days`, `listing_trust`, `last_checked`, `source_url`,
  `commission_text`, `commission_source` and `apply_url`. The matcher uses the stored
  application URL. The public feed filters it for safe public display.
* MCP uses `currency` for `commission_currency` and adds `relevance`, `reason`
  and `payout_method`. These describe a match for supplied content.
* Only the public object includes `maker_name`, `product_tagline`,
  `website_url`, `primary_category`, `category`, `keywords`,
  `tags`, `cookie_duration_days`, `terms`, `product` and optional `placement_history`.

## Validation and versioning

Use a Draft 2020-12 validator. For example, with Python's `jsonschema` installed,
run this from the repository root against one page.

```python
import json
from urllib.request import Request, urlopen
from jsonschema import Draft202012Validator

with open("schemas/offer/v1/offer.schema.json") as schema:
    validator = Draft202012Validator(json.load(schema))
request = Request("https://allagio.dev/v1/offers", headers={"User-Agent": "OfferReader/1.0"})
with urlopen(request) as response:
    offers = json.load(response)["offers"]
for offer in offers:
    validator.validate(offer)
print(f"{len(offers)} offers, 0 errors")
```

The v1 URL identifies the major version. Objects are closed so unexpected fields
fail validation. Keep v1 compatible with existing validators. Publish changes that
invalidate previously valid objects or break existing readers under a new major
URL. For compatible clarifications, update `x-version` and run
`go generate ./internal/handlers/allagio_discovery.go` from `affilio-api` to refresh
the embedded copy. CI checks the bytes, the OpenAPI reference and seeded data.
