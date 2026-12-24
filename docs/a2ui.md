# Allagio A2UI 1.0 surfaces

A surface is an optional, declarative JSON card. The existing API result carries the placement status, fallback content and links. Use those fields whenever a card is missing, unsupported or invalid.

## Request a card

For REST, add `?include_a2ui=true` or `?include_a2ui=1`, or send `Accept: application/a2ui+json`. The response remains a JSON object. The MIME type identifies the embedded surface. Authentication and pagination follow the original endpoint.

For MCP, add the boolean `"include_a2ui": true` to the tool arguments. It defaults to false. For example,

```json
{"name":"find_opportunities","arguments":{"context":"A tutorial on managing shared email inboxes","include_a2ui":true}}
```

| MCP tool | REST request | Added response field |
| --- | --- | --- |
| `find_opportunities` | `POST /v1/revenue/opportunities` | `a2ui_surfaces` for exact matches |
| | `GET /v1/offers` | `a2ui_surfaces` for the current page |
| `prepare_placement` | `POST /v1/placements` | Owner card for pending review or Sponsored card for a committed placement, plus `owner_approval_url` on hosted servers |
| `commit_placement` | `POST /v1/placements/:id/commit` | `a2ui_surface` |
| | `GET /v1/placements/:id` | `a2ui_surface` |
| | `GET /v1/placements` | `placements[i].a2ui_surface` on eligible rows |

Hosted MCP, stdio and `/v1/mcp` return the same card or array at `result._meta["org.a2ui/ui"]` and in `result.structuredContent.a2ui_surface` or `result.structuredContent.a2ui_surfaces`. The text content carries the JSON result too. Render a single copy. With opt-in omitted, hosted MCP still supplies the existing preparation link.

If an opportunity search returns `awaiting_approval`, poll `GET /v1/step-approvals/:id` with the returned `approval_id`. The approved result includes `result.a2ui_surfaces` when the original search requested cards.

## Renderer contract

Check `version`, `mime_type` and the exact template URI. Use `surface_id` as a stable key across repeated reads. The root is a `Card`. Render children in order. The seven allowed components are

| Type | Content |
| --- | --- |
| `Card`, `Column`, `Row` | Ordered `children` array |
| `Text`, `Badge` | Literal `props.text` |
| `Divider` | Separator |
| `Button` | Literal `props.label` and `action` with type `open_url` and a URL |

Use escaped text nodes. Reject unknown components, executable content, HTML, event attributes, alternate action types and unsafe URLs. Resolve root-relative paths against the configured Allagio API origin, including when rendering on WordPress. Allow HTTP(S) or a single leading slash. Reject protocol-relative URLs and embedded credentials. Require a visible **Sponsored** badge and matching `disclosure_label` for owner and placement cards. Preserve the approved copy, disclosure and tracked destination, with `rel="sponsored"` on the public link.

The server binds display values in a flat `data_model`. Renderers need no expression evaluator. Keep private context, owner contacts, payment credentials, bearer tokens and raw receipts out of cards. Validation failures omit the affected card and preserve the original result. Match arrays by `offer_id`. An empty set is `[]`.

## Owner approval

Pending placements can include an owner card when the server hosts the review page (`PUBLIC_BASE_URL` is configured). On API-only servers, follow the base response's `next_action` for operator review.

Both **Approve** and **Decline** navigate to the exact `owner_approval_url` on the configured Allagio origin. Opening the link has no side effects. The creator signs in and reviews the exact placement. The owner page offers approval for a pending proposal and revocation to decline. Owner mutations require the owning session, matching origin and CSRF confirmation. An agent bearer token cannot approve or decline through these controls. Always use the server's placement status to determine the next step.

`max_liability` is a non-binding display string. The ORP liability calculation treats native per-conversion commissions without a volume cap as unbounded. A finite single-currency maximum uses minor units and the currency code. The notice appears for every non-live payment mode.

```json
{
  "version": "1.0",
  "mime_type": "application/a2ui+json",
  "template": "a2ui://allagio/owner-approval/v1",
  "surface_id": "owner-approval:4e99d873-c047-48ce-97e3-3a30a381fd5f",
  "root": {
    "type": "Card",
    "children": [{
      "type": "Column",
      "children": [
        {"type":"Badge","props":{"text":"Sponsored"}},
        {"type":"Text","props":{"text":"Inbox"}},
        {"type":"Text","props":{"text":"Studio"}},
        {"type":"Text","props":{"text":"Try Inbox for shared email."}},
        {"type":"Divider"},
        {"type":"Text","props":{"text":"Maximum liability: Unbounded"}},
        {"type":"Text","props":{"text":"Verified placements in 90 days: 3"}},
        {"type":"Text","props":{"text":"Test mode — no real money moves"}},
        {"type":"Row","children":[{"type":"Button","props":{"label":"Approve"},"action":{"type":"open_url","url":"https://allagio.dev/owner/placements/4e99d873-c047-48ce-97e3-3a30a381fd5f"}},{"type":"Button","props":{"label":"Decline"},"action":{"type":"open_url","url":"https://allagio.dev/owner/placements/4e99d873-c047-48ce-97e3-3a30a381fd5f"}}]}
      ]
    }]
  },
  "data_model": {
    "offer_title": "Inbox",
    "maker_name": "Studio",
    "disclosure_label": "Sponsored",
    "placement_copy": "Try Inbox for shared email.",
    "max_liability": "Unbounded",
    "verified_placements_90d": 3,
    "owner_approval_url": "https://allagio.dev/owner/placements/4e99d873-c047-48ce-97e3-3a30a381fd5f",
    "test_mode_notice": "Test mode — no real money moves"
  }
}
```

## Sponsored placement

Use only a committed, present placement with a tracked receipt. The CTA opens `tracked_url`. The optional `verified_badge` appears for a positive verified count. Use the existing receipt and plugin acknowledgement flow for publication.

```json
{
  "version": "1.0",
  "mime_type": "application/a2ui+json",
  "template": "a2ui://allagio/sponsored-placement/v1",
  "surface_id": "sponsored-placement:4e99d873-c047-48ce-97e3-3a30a381fd5f",
  "root": {
    "type": "Card",
    "children": [{
      "type": "Column",
      "children": [
        {"type":"Badge","props":{"text":"Sponsored"}},
        {"type":"Text","props":{"text":"Inbox"}},
        {"type":"Text","props":{"text":"Try Inbox for shared email.\n\nAffiliate disclosure: I may earn a commission if you buy through this link."}},
        {"type":"Badge","props":{"text":"Verified placements in 90 days: 3"}},
        {"type":"Button","props":{"label":"Learn more"},"action":{"type":"open_url","url":"/v1/go/4e99d873-c047-48ce-97e3-3a30a381fd5f"}}
      ]
    }]
  },
  "data_model": {
    "disclosure_label": "Sponsored",
    "headline": "Inbox",
    "summary": "Try Inbox for shared email.\n\nAffiliate disclosure: I may earn a commission if you buy through this link.",
    "cta_label": "Learn more",
    "tracked_url": "/v1/go/4e99d873-c047-48ce-97e3-3a30a381fd5f",
    "offer_id": "5e9aa84a-5268-4b62-af63-9501067b9610",
    "placement_id": "4e99d873-c047-48ce-97e3-3a30a381fd5f",
    "verified_badge": "Verified placements in 90 days: 3"
  }
}
```

## Offer summary

The display fields summarize public terms, price and audience. The verified count covers the previous 90 days of host-verified placements. Self-reports do not contribute.

```json
{
  "version": "1.0",
  "mime_type": "application/a2ui+json",
  "template": "a2ui://allagio/offer-card/v1",
  "surface_id": "offer-card:5e9aa84a-5268-4b62-af63-9501067b9610",
  "root": {
    "type": "Card",
    "children": [{
      "type": "Column",
      "children": [
        {"type":"Text","props":{"text":"Inbox"}},
        {"type":"Text","props":{"text":"Email"}},
        {"type":"Text","props":{"text":"20%"}},
        {"type":"Text","props":{"text":"free · teams"}},
        {"type":"Text","props":{"text":"Verified placements in 90 days: 3"}},
        {"type":"Text","props":{"text":"Offer ID: 5e9aa84a-5268-4b62-af63-9501067b9610"}}
      ]
    }]
  },
  "data_model": {
    "offer_id": "5e9aa84a-5268-4b62-af63-9501067b9610",
    "offer_title": "Inbox",
    "category": "Email",
    "commission_terms": "20%",
    "budget_audience_fit": "free · teams",
    "verified_placements_90d": 3
  }
}
```
