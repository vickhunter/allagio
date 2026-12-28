package dcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func withOfferQuery(path string, args map[string]interface{}) string {
	q := url.Values{}
	if s, _ := args["q"].(string); strings.TrimSpace(s) != "" {
		q.Set("q", strings.TrimSpace(s))
	}
	if s, _ := args["trust"].(string); strings.TrimSpace(s) != "" {
		q.Set("trust", strings.TrimSpace(s))
	}
	if s, _ := args["category"].(string); strings.TrimSpace(s) != "" {
		q.Set("category", strings.TrimSpace(s))
	}
	if enc := q.Encode(); enc != "" {
		return path + "?" + enc
	}
	return path
}

var PreviewTools = []Tool{{
	Name:        "preview_revenue",
	Description: "Get up to five relevant native offers for content before registration. Preview only: no writes, publication or financial obligations.",
	InputSchema: schema([]string{"context"}, map[string]interface{}{"context": str("Content context, 10–12000 characters")}),
	call: func(c *Client, args map[string]interface{}) (map[string]interface{}, error) {
		return c.Do(http.MethodPost, "/v1/revenue/preview", args)
	},
}, {
	Name:        "browse_offers",
	Description: "Browse the listed offers any agent can see without a key — the public supply feed (GET /v1/offers). The maker_name \"Allagio catalog\" marks a public affiliate program collected by Allagio. The company may not use Allagio. Nobody can negotiate for it through that row. When commission_type is \"quoted\", read commission_text for the terms. A commission_value of 0 is a placeholder. It does not mean zero commission. The feed has no owner-only filter. Trust measures verification, not who added the offer. Every row includes listing_trust: verified (the brand proved it controls the domain), joined (an affiliate link is on file and the listing can be placed only on that publisher's own properties), or unverified (public program information, or a maker listing whose domain is not proved yet). Optional q searches. Optional trust filters to verified, joined, or unverified. An unknown trust is HTTP 400 trust_unknown. Optional category filters to one taxonomy slug. An unknown slug is HTTP 400 category_unknown. Every row includes category, null when the row has none. trust=verified with no verified listings returns an empty list. Buyer fields in product are separate from publisher commissions and terms. Optional audience matches one audience tag case-insensitively. Supply price_max_minor and currency together to find free products and fixed or starting prices within budget in that currency; quote and unknown pricing are excluded. Order is verified, then joined, then unverified, then by category, then a quoted commission before terms on application, then last_checked descending, then id. Optional limit is 1 to 100 (default 50). Optional cursor continues the previous page. The result includes next_cursor, null on the last page. A malformed cursor is HTTP 400 cursor_invalid. A cursor reused with different filters is HTTP 400 cursor_filter.",
	InputSchema: schema(nil, map[string]interface{}{
		"q":               str("Optional search text, such as newsletter tools"),
		"trust":           str("Optional listing_trust filter: verified, joined, or unverified"),
		"category":        str("Optional taxonomy slug, such as ai-video"),
		"audience":        str("Optional case-insensitive audience tag"),
		"price_max_minor": map[string]interface{}{"type": "integer", "minimum": 0, "description": "Optional maximum buyer price in minor currency units. Requires currency."},
		"currency":        str("Three-letter buyer currency code. Requires price_max_minor."),
		"limit":           num("Page size from 1 to 100. Default 50."),
		"cursor":          str("Opaque cursor from next_cursor. Reuse it with the same filters."),
	}),
	call: func(c *Client, args map[string]interface{}) (map[string]interface{}, error) {
		return c.Do(http.MethodGet, browseOffersPath(args), nil)
	},
}}

func browseOffersPath(args map[string]interface{}) string {
	q := url.Values{}
	if s, _ := args["q"].(string); strings.TrimSpace(s) != "" {
		q.Set("q", strings.TrimSpace(s))
	}
	if s, _ := args["trust"].(string); strings.TrimSpace(s) != "" {
		q.Set("trust", strings.TrimSpace(s))
	}
	if s, _ := args["category"].(string); strings.TrimSpace(s) != "" {
		q.Set("category", strings.TrimSpace(s))
	}
	if s, _ := args["cursor"].(string); strings.TrimSpace(s) != "" {
		q.Set("cursor", strings.TrimSpace(s))
	}
	for _, key := range []string{"audience", "currency"} {
		if s, _ := args[key].(string); strings.TrimSpace(s) != "" {
			q.Set(key, strings.TrimSpace(s))
		}
	}
	if raw := args["price_max_minor"]; raw != nil {
		switch n := raw.(type) {
		case float64:
			q.Set("price_max_minor", strconv.FormatFloat(n, 'f', -1, 64))
		case json.Number:
			q.Set("price_max_minor", integerQueryNumber(n))
		default:
			q.Set("price_max_minor", fmt.Sprint(raw))
		}
	}
	if raw, ok := args["limit"]; ok && raw != nil {
		switch n := raw.(type) {
		case float64:
			q.Set("limit", strconv.FormatFloat(n, 'f', -1, 64))
		case int:
			q.Set("limit", strconv.Itoa(n))
		case int64:
			q.Set("limit", strconv.FormatInt(n, 10))
		case json.Number:
			q.Set("limit", integerQueryNumber(n))
		case string:
			if strings.TrimSpace(n) != "" {
				q.Set("limit", strings.TrimSpace(n))
			}
		default:
			q.Set("limit", fmt.Sprint(raw))
		}
	}
	if enc := q.Encode(); enc != "" {
		return "/v1/offers?" + enc
	}
	return "/v1/offers"
}

func integerQueryNumber(n json.Number) string {
	raw := n.String()
	if value, err := n.Int64(); err == nil {
		return strconv.FormatInt(value, 10)
	}
	mantissa := raw
	exponent := 0
	if i := strings.IndexAny(raw, "eE"); i >= 0 {
		var err error
		exponent, err = strconv.Atoi(raw[i+1:])
		if err != nil {
			return raw
		}
		mantissa = raw[:i]
	}
	mantissa, negative := strings.CutPrefix(mantissa, "-")
	whole, fraction, _ := strings.Cut(mantissa, ".")
	digits := strings.TrimLeft(whole+fraction, "0")
	if digits == "" && whole != "" {
		return "0"
	}
	if exponent < len(fraction) {
		withoutTrailingZeros := strings.TrimRight(digits, "0")
		if exponent < len(fraction)-(len(digits)-len(withoutTrailingZeros)) {
			return raw
		}
		digits = digits[:len(digits)-(len(fraction)-exponent)]
	} else {
		zeros := exponent - len(fraction)
		if zeros > 19-len(digits) {
			return raw
		}
		digits += strings.Repeat("0", zeros)
	}
	if negative {
		digits = "-" + digits
	}
	value, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return raw
	}
	return strconv.FormatInt(value, 10)
}

func surfaceOption() map[string]any {
	return map[string]any{"type": "boolean", "default": false, "description": "Include validated A2UI 1.0 cards in structured content and result metadata."}
}

// Keep presentation options out of the placement and matching payloads.
func callSurfaceTool(c *Client, path string, args map[string]any) (map[string]any, error) {
	if value, ok := args["include_a2ui"]; ok {
		include, valid := value.(bool)
		if !valid {
			return nil, fmt.Errorf("include_a2ui must be boolean")
		}
		if include {
			path += "?include_a2ui=true"
		}
		args = bodyWithout(args, "include_a2ui")
	}
	return c.DoSite(http.MethodPost, path, args)
}

const noMatchGuidance = " If GET /v1/offers is empty, clear filters and check back later. For no_match with reason below_relevance, the best score is below 25/100. Try a more relevant article excerpt and call find_opportunities again. Only prepare a matched offer."

var RevenueTools = []Tool{
	{
		Name:        "find_opportunities",
		Description: "Find sponsors that fit your blog post. Start with a fixed price per mention or a trade. A share of sales works only in test mode. Returns up to five relevant native offers for supplied content." + noMatchGuidance + " Opt in to adjacent_opportunities for related, review-only suggestions; they cannot be used to prepare a placement. A configured connection is not proof that checkout tracking has passed a live test.",
		InputSchema: schema([]string{"context"}, map[string]interface{}{
			"context":          str("Article or tutorial context, 10–12000 characters"),
			"include_a2ui":     surfaceOption(),
			"include_adjacent": map[string]interface{}{"type": "boolean", "description": "Include review-only suggestions after exact opportunities, within the same five-result cap."},
		}),
		call: func(c *Client, args map[string]interface{}) (map[string]interface{}, error) {
			return callSurfaceTool(c, "/v1/revenue/opportunities", args)
		},
	},
	{
		Name:        "prepare_placement",
		Description: "Prepare exact copy and mandatory disclosure for a publisher's HTTPS article. Creates an expiring proposal. placement_publish is ask on a new site, so prepare waits for a person and does not publish. A stored auto still waits for a person when the domain is unverified or claim checks are not live. It commits in this call only when the domain is verified and claim checks are live. Look for real in capabilities.checks.claims in GET /.well-known/orp.json. A site key can set that publish step to auto. A held proposal is HTTP 201 with status awaiting_approval and hold_reason, and no error key. hold_reason is domain_unverified, step_ask, or claim_check_unavailable." + noMatchGuidance,
		InputSchema: schema([]string{"offer_id", "surface_url", "context", "copy"}, map[string]interface{}{
			"include_a2ui": surfaceOption(),
			"offer_id":     str("Eligible offer ID"), "surface_url": str("HTTPS article on the publisher's registered domain"), "context": str("Article content used to check relevance"), "copy": str("Proposed recommendation, without invented product claims")}),
		call: func(c *Client, args map[string]interface{}) (map[string]interface{}, error) {
			return callSurfaceTool(c, "/v1/placements", args)
		},
	},
	{
		Name:        "list_agent_tasks",
		Description: "Poll this publisher's durable placement inbox. Pending means owner review; approved means commit once. IDs and receipts persist across agent restarts.",
		InputSchema: schema(nil, map[string]interface{}{}),
		call: func(c *Client, args map[string]interface{}) (map[string]interface{}, error) {
			return c.DoSite(http.MethodGet, "/v1/placements", nil)
		},
	},
	placementTool("get_placement", "Read an owned proposal, its frozen terms, approval status and receipt.", http.MethodGet, "", nil),
	placementTool("commit_placement", "Idempotently commit an unexpired placement. placement_publish ask waits until a person approves it. placement_publish auto is committed by prepare when the domain is verified and claim checks are live. Look for real in capabilities.checks.claims in GET /.well-known/orp.json. A site key can set that publish step to auto. Returns an attribution link and the text. Does not publish. confirm=true cannot replace owner approval.", http.MethodPost, "/commit", nil),
	placementTool("record_placement_receipt", "Record publisher-reported publication evidence after publishing through the owner's existing tool. Requires exact approved copy, disclosure and tracked link. This is not independent publication verification.", http.MethodPost, "/receipt", map[string]interface{}{
		"surface_url": str("Approved article URL"), "published_text": str("Published text including exact copy, disclosure and tracked link"), "evidence": str("Evidence reference or local artifact description")}),
	{
		Name:        "undo_placement",
		Description: "Undo a placement immediately. Revokes it in this request with reason undo. There is no delay.",
		InputSchema: schema([]string{"placement_id"}, map[string]interface{}{"placement_id": str("Placement ID")}),
		call: func(c *Client, args map[string]interface{}) (map[string]interface{}, error) {
			id, err := pathArg(args, "placement_id")
			if err != nil {
				return nil, err
			}
			return callPlacementIdentity(c, http.MethodPost, "/v1/placements/"+url.PathEscape(id)+"/revoke", map[string]interface{}{"reason": "undo"})
		},
	},
	{
		Name:        "restore_placement",
		Description: "Does not restore the placement. Decide and restore require a signed-in dashboard session. Returns a sign in again link to the owner dashboard.",
		InputSchema: schema([]string{"placement_id"}, map[string]interface{}{"placement_id": str("Placement ID that was just undone")}),
		call: func(c *Client, args map[string]interface{}) (map[string]interface{}, error) {
			if _, err := pathArg(args, "placement_id"); err != nil {
				return nil, err
			}
			link := "/owner"
			if c.BaseURL != "" {
				link = strings.TrimRight(c.BaseURL, "/") + "/owner"
			}
			return map[string]interface{}{
				"message":     "Sign in again to restore this placement: " + link,
				"sign_in_url": link,
			}, nil
		},
	},
}

// callPlacementIdentity calls the placement route with the key that is present.
// A site key or bearer wins. A maker key is used when that is the only credential.
// The call returns as soon as the API responds.
func callPlacementIdentity(c *Client, method, path string, payload interface{}) (map[string]interface{}, error) {
	if c.SiteKey != "" || c.Bearer != "" {
		return c.DoSite(method, path, payload)
	}
	if c.MakerKey != "" {
		return c.Do(method, path, payload)
	}
	return nil, fmt.Errorf("publisher verbs need a site key: set %s (the Allagio site api key)", EnvSiteKey)
}

func placementTool(name, description, method, suffix string, props map[string]interface{}) Tool {
	fields := map[string]interface{}{"placement_id": str("Owned placement ID")}
	if name == "commit_placement" {
		fields["include_a2ui"] = surfaceOption()
	}
	required := []string{"placement_id"}
	for key, value := range props {
		fields[key] = value
		required = append(required, key)
	}
	return Tool{Name: name, Description: description, InputSchema: schema(required, fields), call: func(c *Client, args map[string]interface{}) (map[string]interface{}, error) {
		id, err := pathArg(args, "placement_id")
		if err != nil {
			return nil, err
		}
		path := "/v1/placements/" + url.PathEscape(id) + suffix
		body := bodyWithout(args, "placement_id")
		if name == "commit_placement" {
			return callSurfaceTool(c, path, body)
		}
		return c.DoSite(method, path, body)
	}}
}
