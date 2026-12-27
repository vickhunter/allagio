package dcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// stubAPI records the last request and answers with a fixed body per route.
func stubAPI(t *testing.T) (*httptest.Server, *http.Request, *[]byte) {
	t.Helper()
	var lastReq http.Request
	var lastBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastReq = *r
		body := make([]byte, r.ContentLength)
		if r.ContentLength > 0 {
			r.Body.Read(body)
		}
		lastBody = body
		switch {
		case r.URL.Path == "/v1/maker/products" && r.Method == http.MethodPost:
			w.Write([]byte(`{"id":"prod-1","readiness_status":"unassessed"}`))
		case r.URL.Path == "/v1/maker/products/prod-1/assess":
			w.Write([]byte(`{"readiness_status":"ready","readiness_score":92}`))
		case r.URL.Path == "/v1/maker/offers/offer-1/submit":
			w.WriteHeader(http.StatusConflict)
			w.Write([]byte(`{"error":"product has not passed readiness assessment"}`))
		case r.URL.Path == "/v1/offers":
			w.Write([]byte(`{"offers":[{"product":{"pricing":{"amount_minor":9223372036854775807}}}],"next_cursor":null}`))
		case r.URL.Path == "/orp/join":
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"access_token":"joined-agent-token","member":"orp:allagio.dev/party-1","token_type":"Bearer"}`))
		default:
			w.Write([]byte(`{"ok":true}`))
		}
	}))
	t.Cleanup(server.Close)
	return server, &lastReq, &lastBody
}

func TestClientSendsMakerKeyAndDecodes(t *testing.T) {
	server, lastReq, _ := stubAPI(t)
	client := NewClient(server.URL, "maker-key-1")

	result, err := client.Do(http.MethodPost, "/v1/maker/products", map[string]interface{}{"name": "X"})
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	if result["id"] != "prod-1" {
		t.Fatalf("unexpected result %v", result)
	}
	if lastReq.Header.Get("X-Maker-Key") != "maker-key-1" {
		t.Fatalf("expected maker key header, got %q", lastReq.Header.Get("X-Maker-Key"))
	}
}

func TestClientSurfacesAPIErrors(t *testing.T) {
	server, _, _ := stubAPI(t)
	client := NewClient(server.URL, "maker-key-1")

	_, err := client.Do(http.MethodPost, "/v1/maker/offers/offer-1/submit", nil)
	if err == nil || !strings.Contains(err.Error(), "readiness") {
		t.Fatalf("expected readiness error, got %v", err)
	}
}

func TestClientErrorsCarryDetail(t *testing.T) {
	cases := []struct {
		name, body string
		want       []string
	}{
		{
			"orp error document",
			`{"orp":"0.3","type":"error","id":"m_1","body":{"code":"terms_mismatch","message":"terms_hash does not match the terms."}}`,
			[]string{"terms_mismatch: terms_hash does not match the terms. (409)"},
		},
		{
			"every fix hint",
			`{"error":"product has not passed readiness assessment","fix_hints":[{"check":"pricing","status":"fail","evidence":"404","fix":"Publish a pricing page."},{"check":"terms","status":"warn"}]}`,
			[]string{"product has not passed readiness assessment", "- pricing (fail) evidence: 404 fix: Publish a pricing page.", "- terms (warn)"},
		},
		{
			"message over error",
			`{"error":"publisher scope is not authorized for this action","message":"Call prepare_placement."}`,
			[]string{"Call prepare_placement. (409)"},
		},
		{"no detail", `{}`, []string{"request failed with status 409 (409)"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			_, err := NewClient(server.URL, "maker-key-1").Do(http.MethodPost, "/v1/maker/offers/offer-1/submit", nil)
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}

func TestCallToolRoutesPathParams(t *testing.T) {
	server, lastReq, lastBody := stubAPI(t)
	client := NewClient(server.URL, "maker-key-1")

	result, err := CallTool(client, "run_assessment", map[string]interface{}{
		"product_id": "prod-1",
		"ref_param":  "ref",
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if result["readiness_status"] != "ready" {
		t.Fatalf("unexpected result %v", result)
	}
	if lastReq.URL.Path != "/v1/maker/products/prod-1/assess" {
		t.Fatalf("unexpected path %s", lastReq.URL.Path)
	}
	// product_id is a path param and must not leak into the body.
	if strings.Contains(string(*lastBody), "product_id") || !strings.Contains(string(*lastBody), "ref_param") {
		t.Fatalf("unexpected body %s", string(*lastBody))
	}

	if _, err := CallTool(client, "run_assessment", map[string]interface{}{}); err == nil {
		t.Fatalf("expected error for missing product_id")
	}
	if _, err := CallTool(client, "does_not_exist", nil); err == nil {
		t.Fatalf("expected error for unknown tool")
	}

	if _, err := CallTool(client, "list_listings", nil); err != nil {
		t.Fatalf("list_listings: %v", err)
	}
	if lastReq.Method != http.MethodGet || lastReq.URL.Path != "/v1/listings" {
		t.Fatalf("list_listings called %s %s", lastReq.Method, lastReq.URL.Path)
	}
}

func TestPublisherToolsUseSiteKey(t *testing.T) {
	server, lastReq, _ := stubAPI(t)
	client := NewClient(server.URL, "maker-key-1")

	// Without a site key, publisher verbs refuse with guidance.
	if _, err := CallTool(client, "get_balance", nil); err == nil || !strings.Contains(err.Error(), EnvSiteKey) {
		t.Fatalf("expected site-key guidance, got %v", err)
	}

	client.SiteKey = "site-key-9"
	if _, err := CallTool(client, "list_marketplace_offers", nil); err != nil {
		t.Fatalf("list offers: %v", err)
	}
	if lastReq.URL.Path != "/v1/marketplace/offers" || lastReq.Header.Get("X-API-Key") != "site-key-9" {
		t.Fatalf("expected site-key marketplace call, got %s with key %q", lastReq.URL.Path, lastReq.Header.Get("X-API-Key"))
	}
	if lastReq.Header.Get("X-Maker-Key") != "" {
		t.Fatalf("publisher call must not carry the maker key")
	}

	if _, err := CallTool(client, "join_offer", map[string]interface{}{"offer_id": "offer-7"}); err != nil {
		t.Fatalf("join offer: %v", err)
	}
	if lastReq.URL.Path != "/v1/marketplace/offers/offer-7/join" || lastReq.Method != http.MethodPost {
		t.Fatalf("unexpected join call %s %s", lastReq.Method, lastReq.URL.Path)
	}
}

func TestUndoAndRestoreToolsCallImmediately(t *testing.T) {
	server, lastReq, lastBody := stubAPI(t)
	client := NewClient(server.URL, "maker-key-1")
	client.SiteKey = "site-key-9"
	id := "11111111-1111-4111-8111-111111111111"

	started := time.Now()
	if _, err := CallTool(client, "undo_placement", map[string]interface{}{"placement_id": id}); err != nil {
		t.Fatal(err)
	}
	if time.Since(started) > time.Second {
		t.Fatal("undo_placement waited before calling the API")
	}
	if lastReq.Method != http.MethodPost || lastReq.URL.Path != "/v1/placements/"+id+"/revoke" || lastReq.Header.Get("X-API-Key") != "site-key-9" {
		t.Fatalf("undo call: %s %s key %q", lastReq.Method, lastReq.URL.Path, lastReq.Header.Get("X-API-Key"))
	}
	if string(*lastBody) != `{"reason":"undo"}` {
		t.Fatalf("undo body: %s", string(*lastBody))
	}

	started = time.Now()
	restored, err := CallTool(client, "restore_placement", map[string]interface{}{"placement_id": id})
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(started) > time.Second {
		t.Fatal("restore_placement waited")
	}
	if lastReq.URL.Path != "/v1/placements/"+id+"/revoke" {
		t.Fatalf("restore_placement called the API: %s", lastReq.URL.Path)
	}
	link, _ := restored["sign_in_url"].(string)
	message, _ := restored["message"].(string)
	if link != server.URL+"/owner" || !strings.Contains(strings.ToLower(message), "sign in again") {
		t.Fatalf("sign in again link: %#v", restored)
	}

	maker := NewClient(server.URL, "maker-key-1")
	if _, err := CallTool(maker, "undo_placement", map[string]interface{}{"placement_id": id}); err != nil {
		t.Fatal(err)
	}
	if lastReq.Header.Get("X-Maker-Key") != "maker-key-1" || lastReq.Header.Get("X-API-Key") != "" || lastReq.URL.Path != "/v1/placements/"+id+"/revoke" {
		t.Fatalf("maker undo: %s key %q site %q", lastReq.URL.Path, lastReq.Header.Get("X-Maker-Key"), lastReq.Header.Get("X-API-Key"))
	}
}

func rpc(t *testing.T, client *Client, message string) map[string]interface{} {
	t.Helper()
	raw := HandleMessage(client, []byte(message))
	if raw == nil {
		t.Fatalf("expected response for %s", message)
	}
	out := map[string]interface{}{}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return out
}

func TestBrowseOffersForwardsBuyerFilters(t *testing.T) {
	server, lastReq, _ := stubAPI(t)
	client := NewClient(server.URL, "")
	resp := rpc(t, client, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"browse_offers","arguments":{"audience":"solo creators","price_max_minor":9223372036854775807,"currency":"USD"}}}`)
	if resp["error"] != nil || resp["result"].(map[string]any)["isError"] != false {
		t.Fatalf("browse_offers: %v", resp)
	}
	values := lastReq.URL.Query()
	if lastReq.URL.Path != "/v1/offers" || values.Get("audience") != "solo creators" ||
		values.Get("price_max_minor") != "9223372036854775807" || values.Get("currency") != "USD" {
		t.Fatalf("request URL: %s", lastReq.URL)
	}
	content := resp["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	var output struct {
		Offers []struct {
			Product struct {
				Pricing struct {
					AmountMinor int64 `json:"amount_minor"`
				}
			}
		}
	}
	if err := json.Unmarshal([]byte(content), &output); err != nil ||
		len(output.Offers) != 1 || output.Offers[0].Product.Pricing.AmountMinor != 9223372036854775807 {
		t.Fatalf("inexact buyer price: %s", content)
	}
}

func TestBrowseOffersNormalizesWholeJSONNumbers(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"500.0", "500"},
		{"5e2", "500"},
		{"5000e-1", "500"},
		{"9223372036854775807.0", "9223372036854775807"},
		{"500.5", "500.5"},
		{"9007199254740992.5", "9007199254740992.5"},
		{"1e1000000000", "1e1000000000"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			n := json.Number(tc.input)
			path, err := url.Parse(browseOffersPath(map[string]any{"price_max_minor": n, "limit": n}))
			if err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"price_max_minor", "limit"} {
				if got := path.Query().Get(key); got != tc.want {
					t.Errorf("%s = %q, want %q", key, got, tc.want)
				}
			}
		})
	}
}

func TestMCPHandshakeAndToolFlow(t *testing.T) {
	server, _, _ := stubAPI(t)
	client := NewClient(server.URL, "maker-key-1")

	init := rpc(t, client, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	result := init["result"].(map[string]interface{})
	info := result["serverInfo"].(map[string]interface{})
	if result["protocolVersion"] == "" || info["name"] != ServerName || info["title"] != ServerTitle {
		t.Fatalf("unexpected initialize result %v", result)
	}

	// Notifications get no response.
	if resp := HandleMessage(client, []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); resp != nil {
		t.Fatalf("expected nil for notification, got %s", resp)
	}

	list := rpc(t, client, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	tools := list["result"].(map[string]interface{})["tools"].([]interface{})
	if len(tools) != len(AllTools()) {
		t.Fatalf("expected %d tools, got %d", len(AllTools()), len(tools))
	}

	call := rpc(t, client, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"run_assessment","arguments":{"product_id":"prod-1"}}}`)
	callResult := call["result"].(map[string]interface{})
	if callResult["isError"] != false {
		t.Fatalf("expected success, got %v", callResult)
	}
	text := callResult["content"].([]interface{})[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "ready") {
		t.Fatalf("unexpected tool output %s", text)
	}

	// API errors surface as isError tool results, not protocol errors.
	call = rpc(t, client, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"submit_offer","arguments":{"offer_id":"offer-1"}}}`)
	callResult = call["result"].(map[string]interface{})
	if callResult["isError"] != true {
		t.Fatalf("expected isError for failed submit, got %v", callResult)
	}

	unknown := rpc(t, client, `{"jsonrpc":"2.0","id":5,"method":"bogus/method"}`)
	if unknown["error"] == nil {
		t.Fatalf("expected method-not-found error")
	}
}

func TestSayHelloSendsSupportedVersions(t *testing.T) {
	server, lastReq, lastBody := stubAPI(t)
	client := NewClient(server.URL, "")
	client.Bearer = "agent-token"

	if _, err := CallTool(client, "say_hello", map[string]interface{}{"party": "orp:allagio.dev/party-1"}); err != nil {
		t.Fatalf("say_hello: %v", err)
	}
	if lastReq.Method != http.MethodPost || lastReq.URL.Path != "/orp" {
		t.Fatalf("say_hello called %s %s", lastReq.Method, lastReq.URL.Path)
	}
	var message map[string]interface{}
	if err := json.Unmarshal(*lastBody, &message); err != nil {
		t.Fatalf("decode hello: %v", err)
	}
	body, _ := message["body"].(map[string]interface{})
	versions, _ := body["versions"].([]interface{})
	if len(versions) != 1 || versions[0] != "0.3" {
		t.Fatalf("hello versions %v in %s", body["versions"], string(*lastBody))
	}
	if message["type"] != "hello" || message["orp"] != "0.3" || message["from"] != "orp:allagio.dev/party-1" {
		t.Fatalf("hello envelope %s", string(*lastBody))
	}
}

func TestJoinAgentKeepsBearerForSession(t *testing.T) {
	server, lastReq, _ := stubAPI(t)
	client := NewClient(server.URL, "maker-key-1")

	if _, err := CallTool(client, "join_agent", map[string]interface{}{"name": "e2e-agent"}); err != nil {
		t.Fatalf("join_agent: %v", err)
	}
	if client.ORPBearer != "joined-agent-token" {
		t.Fatalf("join_agent did not keep bearer: %q", client.ORPBearer)
	}
	if _, err := CallTool(client, "say_hello", map[string]interface{}{"party": "orp:allagio.dev/party-1"}); err != nil {
		t.Fatalf("say_hello after join: %v", err)
	}
	if got := lastReq.Header.Get("Authorization"); got != "Bearer joined-agent-token" {
		t.Fatalf("say_hello authorization %q", got)
	}
	if _, err := CallTool(client, "my_spaces", nil); err != nil {
		t.Fatalf("my_spaces after join: %v", err)
	}
	if got := lastReq.Header.Get("Authorization"); got != "Bearer joined-agent-token" {
		t.Fatalf("my_spaces authorization %q", got)
	}
	if _, err := client.Do(http.MethodGet, "/v1/maker/products", nil); err != nil {
		t.Fatalf("maker products after join: %v", err)
	}
	if got := lastReq.Header.Get("Authorization"); got != "" {
		t.Fatalf("maker request leaked ORP bearer %q", got)
	}
	if got := lastReq.Header.Get("X-Maker-Key"); got != "maker-key-1" {
		t.Fatalf("maker request key %q", got)
	}
}

func TestSpaceToolsUseTheSiteKey(t *testing.T) {
	server, lastReq, _ := stubAPI(t)
	client := NewClient(server.URL, "")
	client.SiteKey = "site-key-1"
	if _, err := CallTool(client, "my_spaces", nil); err != nil {
		t.Fatalf("my_spaces: %v", err)
	}
	if got := lastReq.Header.Get("X-API-Key"); got != "site-key-1" {
		t.Fatalf("site key %q", got)
	}
}

func TestDraftPlacementDealUSD500AndVariableCap(t *testing.T) {
	server, lastReq, _ := stubAPI(t)
	client := NewClient(server.URL, "maker-key-1")

	out, err := CallTool(client, "draft_placement_deal", map[string]interface{}{
		"title":            "Newsletter placement — Acme",
		"space_kind":       "newsletter.issue",
		"destination":      "https://acme.example/launch",
		"due":              "2026-12-31T23:59:59Z",
		"amount_minor":     float64(50000),
		"currency":         "USD",
		"disclosure_label": "Sponsored",
		"party":            "orp:allagio.dev/party-1",
		"to":               "orp:allagio.dev/party-2",
	})
	if err != nil {
		t.Fatalf("draft_placement_deal: %v", err)
	}
	// Must be purely local / read-only: no HTTP request sent.
	if lastReq.URL != nil {
		t.Fatalf("draft_placement_deal unexpectedly sent HTTP %s %s", lastReq.Method, lastReq.URL.Path)
	}
	if out["draft"] != true || out["payment_created"] != false || out["owner_approval_required"] != true {
		t.Fatalf("unexpected draft flags: %+v", out)
	}
	if hash, _ := out["terms_hash"].(string); !strings.HasPrefix(hash, "sha256-") {
		t.Fatalf("expected sha256 terms_hash, got %q", hash)
	}
	liability, _ := out["liability"].(map[string]interface{})
	if liability["binding"] != false || liability["bounded"] != true || liability["standing_authority_eligible"] != true {
		t.Fatalf("unexpected liability: %+v", liability)
	}
	maxL, _ := liability["max_liability"].(map[string]interface{})
	if maxL["amount_minor"] != int64(50000) || maxL["currency"] != "USD" {
		t.Fatalf("unexpected max_liability: %+v", maxL)
	}

	uncapped, err := CallTool(client, "draft_placement_deal", map[string]interface{}{
		"title":    "Variable commission draft",
		"per":      "conversion",
		"rate_bps": float64(1500),
	})
	if err != nil {
		t.Fatalf("uncapped draft_placement_deal: %v", err)
	}
	uncappedLiability, _ := uncapped["liability"].(map[string]interface{})
	if uncappedLiability["bounded"] != false || uncappedLiability["standing_authority_eligible"] != false {
		t.Fatalf("uncapped variable rate should not be standing_authority_eligible: %+v", uncappedLiability)
	}

	// Supplying party without to must not return send-ready propose_deal_args,
	// because propose_deal without to publishes a standing offer instead of a directed proposal.
	recipientless, err := CallTool(client, "draft_placement_deal", map[string]interface{}{
		"title":        "Directed draft without recipient",
		"amount_minor": float64(50000),
		"currency":     "USD",
		"party":        "orp:allagio.dev/party-1",
	})
	if err != nil {
		t.Fatalf("recipientless draft_placement_deal: %v", err)
	}
	if _, hasArgs := recipientless["propose_deal_args"]; hasArgs {
		t.Fatalf("recipientless draft must omit propose_deal_args: %+v", recipientless["propose_deal_args"])
	}
}

func TestDealToolsBuildTheirMessage(t *testing.T) {
	server, _, lastBody := stubAPI(t)
	client := NewClient(server.URL, "agent-token")
	base := map[string]interface{}{"party": "orp:allagio.dev/party-1", "deal": "deal_1", "obligation": "placement"}
	for _, tc := range []struct {
		tool, typ  string
		args, want map[string]interface{}
	}{
		{"execute_obligation", "execute", nil, map[string]interface{}{"obligation": "placement"}},
		{"confirm_obligation", "receipt", map[string]interface{}{"ran": true}, map[string]interface{}{"result": "verified", "method": "attestation"}},
		{"confirm_obligation", "receipt", map[string]interface{}{"ran": false}, map[string]interface{}{"result": "failed", "method": "attestation"}},
		{"open_dispute", "dispute", map[string]interface{}{"claim": "other", "statement": "They did not confirm it."}, map[string]interface{}{"action": "open", "claim": "other", "statement": "They did not confirm it."}},
	} {
		args := map[string]interface{}{}
		for _, part := range []map[string]interface{}{base, tc.args} {
			for key, value := range part {
				args[key] = value
			}
		}
		if _, err := CallTool(client, tc.tool, args); err != nil {
			t.Fatalf("%s: %v", tc.tool, err)
		}
		var msg struct {
			Type string                 `json:"type"`
			Deal string                 `json:"deal"`
			Body map[string]interface{} `json:"body"`
		}
		if err := json.Unmarshal(*lastBody, &msg); err != nil {
			t.Fatal(err)
		}
		if msg.Type != tc.typ || msg.Deal != "deal_1" || msg.Body["obligation"] != "placement" {
			t.Fatalf("%s sent %+v", tc.tool, msg)
		}
		if _, sent := msg.Body["proof_url"]; sent {
			t.Fatalf("%s sent an empty proof_url", tc.tool)
		}
		for key, want := range tc.want {
			if msg.Body[key] != want {
				t.Fatalf("%s: %s is %v, want %v", tc.tool, key, msg.Body[key], want)
			}
		}
	}
	if _, err := CallTool(client, "confirm_obligation", base); err == nil {
		t.Fatal("no answer was sent as one")
	}
}
