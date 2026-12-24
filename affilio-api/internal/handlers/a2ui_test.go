package handlers

import (
	"context"
	"encoding/json"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"affilio-api/internal/a2ui"
	"affilio-api/internal/dcp"
	"github.com/gin-gonic/gin"
)

func checkedSurface(t *testing.T, value any, template string) a2ui.Surface {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var s a2ui.Surface
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	if err := a2ui.ValidateSurface(s); err != nil || s.Template != template {
		t.Fatalf("expected %s, got %s (%v)", template, s.Template, err)
	}
	for _, private := range []string{"publisher@example.com", "private-context", "site-key-revenue-test", "campaign_id", "landing_url", "surface_url", "owner_email", "payment_mode", "api_key", "access_token"} {
		if strings.Contains(string(raw), private) {
			t.Fatalf("unexpected %q in surface", private)
		}
	}
	return s
}

func TestOfferPrice(t *testing.T) {
	for _, tc := range []struct {
		minor int64
		code  string
		want  string
	}{
		{1000, "JPY", "1000 JPY"},
		{1099, "USD", "10.99 USD"},
		{7, "KWD", "0.007 KWD"},
		{9007199254740993, "EUR", "90071992547409.93 EUR"},
		{123, "ZZZ", "123 minor units ZZZ"},
	} {
		if got := offerPrice(tc.minor, tc.code); got != tc.want {
			t.Errorf("offerPrice(%d, %s) = %q, want %q", tc.minor, tc.code, got, tc.want)
		}
	}
}

func TestA2UIRESTAndMCP(t *testing.T) {
	db, _, siteKey, offerID, _ := testPaidCampaign(t)
	h, r, server := hostedTestServer(t, db)
	owner, cookie := testOwnerSession(t, h, "publisher-owner", "publisher@example.com")
	claim := ownerForm(t, h, r, cookie, "/owner/accounts", url.Values{"csrf": {owner.CSRF}, "role": {"publisher"}, "api_key": {siteKey}})
	if claim.Code != 303 {
		t.Fatal("claim failed")
	}
	if _, err := db.Pool.Exec(context.Background(), `UPDATE product_connections SET configuration_verified_at=NOW(),live_mode=false`); err != nil {
		t.Fatal(err)
	}
	public := gin.New()
	public.GET("/v1/offers", (&AgentEntry{DB: db}).PublicOffers)

	request := func(method, path string, payload any, mode string) map[string]any {
		t.Helper()
		router := r
		headers := map[string]string{"X-API-Key": siteKey}
		if path == "/v1/offers" {
			router = public
		}
		switch mode {
		case "query":
			path += "?include_a2ui=true"
		case "header":
			headers["Accept"] = "application/json, " + a2ui.MimeType
		}
		rec, out := postJSON(t, router, method, path, payload, headers)
		if rec.Code < 200 || rec.Code >= 300 {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		if mode == "" && (strings.Contains(rec.Body.String(), "a2ui_") || out["owner_approval_url"] != nil) {
			t.Fatalf("default REST response changed on %s", path)
		}
		return out
	}
	const article = "InboxPilot email inbox productivity tutorial private-context"
	proposal := func(slug string) map[string]any {
		return map[string]any{"offer_id": offerID, "surface_url": "https://publisher.example.com/" + slug, "context": article, "copy": "Consider InboxPilot for organizing an email inbox."}
	}
	approve := func(id string) {
		t.Helper()
		rec := ownerForm(t, h, r, cookie, "/owner/placements/"+id+"/approve", url.Values{"csrf": {owner.CSRF}})
		if rec.Code != 303 {
			t.Fatalf("owner approval: %d", rec.Code)
		}
	}
	for _, route := range []struct {
		method, path string
		args         any
	}{
		{"GET", "/v1/offers", nil}, {"POST", "/v1/revenue/opportunities", map[string]any{"context": article}},
	} {
		base := request(route.method, route.path, route.args, "")
		for _, mode := range []string{"query", "header"} {
			out := request(route.method, route.path, route.args, mode)
			cards, ok := out["a2ui_surfaces"].([]any)
			if !ok || len(cards) != 1 {
				t.Fatalf("%s: expected one offer card", route.path)
			}
			card := checkedSurface(t, cards[0], a2ui.TemplateOfferCard)
			if card.DataModel["offer_id"] != offerID {
				t.Fatal("wrong offer")
			}
			delete(out, "a2ui_surfaces")
			if !reflect.DeepEqual(out, base) {
				t.Fatalf("base data changed on %s", route.path)
			}
		}
	}
	request("POST", "/v1/placements", proposal("default"), "")
	_, apiOnly := newStepModeRouter(db, nil)
	rec, held := postJSON(t, apiOnly, "POST", "/v1/placements?include_a2ui=true", proposal("api-only"), map[string]string{"X-API-Key": siteKey})
	if rec.Code != 201 || held["status"] != "awaiting_approval" || held["owner_approval_url"] != nil || held["a2ui_surface"] != nil {
		t.Fatalf("unexpected API-only response: %d %v", rec.Code, held)
	}
	for _, mode := range []string{"query", "header"} {
		prepared := request("POST", "/v1/placements", proposal(mode), mode)
		id := prepared["placement"].(map[string]any)["id"].(string)
		card := checkedSurface(t, prepared["a2ui_surface"], a2ui.TemplateOwnerApproval)
		if card.DataModel["owner_approval_url"] != prepared["owner_approval_url"] || prepared["owner_approval_url"] != h.BaseURL+"/owner/placements/"+id ||
			card.DataModel["test_mode_notice"] != "Test mode — no real money moves" || card.DataModel["max_liability"] != "Unbounded" {
			t.Fatal("missing review link, liability or test notice")
		}
		path := "/v1/placements/" + id
		if request("GET", path, nil, mode)["a2ui_surface"] != nil {
			t.Fatal("pending placement has a public card")
		}
		approve(id)
		commit := request("POST", path+"/commit", nil, mode)
		sponsored := checkedSurface(t, commit["a2ui_surface"], a2ui.TemplateSponsoredPlacement)
		if sponsored.DataModel["tracked_url"] != "/v1/go/"+id || sponsored.DataModel["placement_id"] != id || sponsored.DataModel["offer_id"] != offerID {
			t.Fatal("incorrect attribution")
		}
		delete(commit, "a2ui_surface")
		if !reflect.DeepEqual(commit, request("POST", path+"/commit", nil, "")) {
			t.Fatal("commit payload changed")
		}
		status := request("GET", path, nil, mode)
		inbox := request("GET", "/v1/placements", nil, mode)
		for _, row := range inbox["placements"].([]any) {
			item := row.(map[string]any)
			if item["id"] == id && !reflect.DeepEqual(item["a2ui_surface"], status["a2ui_surface"]) {
				t.Fatal("inbox card differs")
			}
			delete(item, "a2ui_surface")
		}
		if !reflect.DeepEqual(sponsored, checkedSurface(t, status["a2ui_surface"], a2ui.TemplateSponsoredPlacement)) {
			t.Fatal("status card differs")
		}
		delete(status, "a2ui_surface")
		if !reflect.DeepEqual(status, request("GET", path, nil, "")) || !reflect.DeepEqual(inbox, request("GET", "/v1/placements", nil, "")) {
			t.Fatal("base placement fetch changed")
		}
	}
	unsafe := proposal("unsafe")
	unsafe["copy"] = "InboxPilot <b>email</b>"
	fallback := request("POST", "/v1/placements", unsafe, "query")
	if fallback["a2ui_surface"] != nil || fallback["owner_approval_url"] == nil {
		t.Fatal("expected safe fallback")
	}

	// The stdio and /v1/mcp adapters share this JSON-RPC entry point.
	client := dcp.NewClient(server.URL, "")
	client.SiteKey = siteKey
	call := func(name string, args map[string]any, include bool) map[string]any {
		t.Helper()
		args["include_a2ui"] = include
		raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
		var response struct{ Result map[string]any }
		if err := json.Unmarshal(dcp.HandleMessage(client, raw), &response); err != nil {
			t.Fatal(err)
		}
		result := response.Result
		if result["isError"] != false {
			t.Fatalf("tool failed: %s", name)
		}
		content := result["content"].([]any)[0].(map[string]any)["text"].(string)
		var out map[string]any
		if err := json.Unmarshal([]byte(content), &out); err != nil {
			t.Fatal(err)
		}
		if include {
			key := "a2ui_surface"
			if name == "find_opportunities" {
				key = "a2ui_surfaces"
			}
			if !reflect.DeepEqual(result["structuredContent"], out) || out[key] == nil || !reflect.DeepEqual(result["_meta"].(map[string]any)["org.a2ui/ui"], out[key]) {
				t.Fatalf("missing metadata for %s", name)
			}
		} else if len(result) != 2 || strings.Contains(content, "a2ui_") || out["owner_approval_url"] != nil {
			t.Fatalf("default text result changed: %s", name)
		}
		return out
	}
	for _, include := range []bool{false, true} {
		call("find_opportunities", map[string]any{"context": article}, include)
		slug := "mcp-default"
		if include {
			slug = "mcp-opt-in"
		}
		prepared := call("prepare_placement", proposal(slug), include)
		id := prepared["placement"].(map[string]any)["id"].(string)
		approve(id)
		call("commit_placement", map[string]any{"placement_id": id}, include)
	}
}
