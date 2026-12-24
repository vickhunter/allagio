# Allagio card surfaces

The placement field `a2ui_surface` contains one [A2UI 1.0 createSurface message](https://a2ui.org/specification/v1.0-a2ui/#createsurface) of type `application/a2ui+json`. WordPress accepts a decoded object or its JSON string. The optional sibling `a2ui_content_type` defaults to that media type.

```json
{
  "version": "1.0",
  "createSurface": {
    "surfaceId": "letterfold-placement",
    "catalogId": "a2ui://allagio/sponsored-placement/v1",
    "components": [],
    "dataModel": {}
  }
}
```

Populate the two empty slots above with the exact component list and data below. The template URI selects a closed catalog. Only Card, Column, Row, Text, Badge, Divider and Button are supported. The list fixes IDs, child order, bindings and actions. Unknown fields, alternate bindings and extra components invalidate the entire card. Use public business copy, opaque IDs and aggregate counts only. Exclude personal information, credentials, markup and scripts.

- `a2ui://allagio/sponsored-placement/v1` uses [Sponsored components](../affilio-wp/includes/sponsored-components.json) and [sample data](../affilio-wp/tests/fixtures/sponsored-data.json). The optional `verified_badge` is a nonnegative integer for the last 90 days. The badge slot stays in the template when its value is absent. WordPress requires the committed placement ID and approved copy as the summary. It validates the HTTP(S) tracked URL and uses the site's own tracking proxy for this placement. Invalid or missing surfaces use the original paragraph.
- `a2ui://allagio/owner-approval/v1` uses [Owner components](../packages/a2ui-preview/src/owner-components.json) and [preview data](../packages/a2ui-preview/src/samples.ts). Supply the bounded USD `max_liability` in minor units and `verified_placements_90d` as a nonnegative integer. Approve and Decline hand off to the authenticated owner placement page for confirmation. The preview has no authority to submit decisions.
- Both templates require the exact disclosure label `Sponsored`. The renderer owns its visibility, styling and semantics.
