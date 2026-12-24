package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/dcp"
	"github.com/gin-gonic/gin"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const offerSchemaURL = "https://allagio.dev/schemas/offer/v1/offer.schema.json"

func compileOfferSchema(t *testing.T, raw []byte) *jsonschema.Schema {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["$id"] != offerSchemaURL || doc["x-version"] != "1.0.0" {
		t.Fatal("unexpected offer schema ID or version")
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	if err := compiler.AddResource(offerSchemaURL, doc); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile(offerSchemaURL)
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func validateOfferFeed(t *testing.T, schema *jsonschema.Schema, feed map[string]any) []any {
	t.Helper()
	offers, ok := feed["offers"].([]any)
	if !ok {
		t.Fatal("expected an offers array")
	}
	for i, offer := range offers {
		if err := schema.Validate(offer); err != nil {
			t.Fatalf("offers[%d]: %v", i, err)
		}
	}
	t.Logf("%d offers validated, 0 errors", len(offers))
	return offers
}

// Scenario: an external agent builder follows Allagio discovery without credentials.
func TestPublicOfferDiscovery(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	_, id := seedListedOffer(t, db, t.Name(), "maker@example.com", "Example Notes")
	_, entry, router := newEntryTest(t, db)
	router.GET("/.well-known/allagio.json", ServeAllagioDiscovery(""))
	(&ORPHost{Entry: entry}).Mount(router)
	server := httptest.NewServer(router)
	defer server.Close()

	discovery := getJSON(t, server.URL+"/.well-known/allagio.json")
	docs := discovery["docs"].(map[string]any)
	schemaURL, _ := docs["offer_schema"].(string)
	feedURL, _ := docs["offer_feed"].(string)
	if schemaURL != server.URL+"/schemas/offer/v1/offer.schema.json" || feedURL != server.URL+"/v1/offers" {
		t.Fatalf("unexpected discovery links: %v", docs)
	}
	resp, err := http.Get(schemaURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/schema+json" {
		t.Fatalf("schema: %s, %s", resp.Status, resp.Header.Get("Content-Type"))
	}
	var raw bytes.Buffer
	if _, err := raw.ReadFrom(resp.Body); err != nil {
		t.Fatal(err)
	}
	canonical, err := os.ReadFile(filepath.Join(repoRoot(t), "schemas/offer/v1/offer.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw.Bytes(), canonical) {
		t.Fatal("served schema differs from v1 source, run go generate ./internal/handlers/allagio_discovery.go")
	}
	schema := compileOfferSchema(t, raw.Bytes())
	offers := validateOfferFeed(t, schema, getJSON(t, feedURL))
	if len(offers) != 1 || offers[0].(map[string]any)["offer_id"] != id {
		t.Fatal("expected the seeded listed offer")
	}
	detail := getJSON(t, feedURL+"/"+id)
	if !reflect.DeepEqual(detail["offer"], offers[0]) {
		t.Fatal("offer detail differs from feed")
	}
	orp := getJSON(t, server.URL+"/orp/schemas/0.4/messages/offer.schema.json")
	if orp["$id"] != "https://allagio.dev/orp/schemas/0.4/messages/offer.schema.json" || orp["title"] != "OfferMessage" {
		t.Fatal("expected the ORP 0.4 offer message schema")
	}
	drifted := offers[0].(map[string]any)
	drifted["commission_value"] = "30"
	if err := schema.Validate(drifted); err == nil {
		t.Fatal("validator accepted a string commission_value")
	}
	t.Log("rejected drifted commission_value")
}

func TestPublicOfferOpenAPI(t *testing.T) {
	const base = "https://allagio.dev"
	r := gin.New()
	(&AgentEntry{BaseURL: base}).Mount(r)
	doc := getJSONMap(t, r, "/openapi.json")

	proxy := gin.New()
	proxy.GET("/openapi.json", ServeOpenAPI(""))
	rec, forwarded := postJSON(t, proxy, http.MethodGet, "http://allagio.dev/openapi.json", nil, map[string]string{"X-Forwarded-Proto": "https"})
	if rec.Code != http.StatusOK {
		t.Fatalf("proxied OpenAPI: %d", rec.Code)
	}
	if !reflect.DeepEqual(forwarded, doc) {
		t.Fatal("OpenAPI behind a TLS proxy must match the configured HTTPS document")
	}

	paths := doc["paths"].(map[string]any)
	jsonContent := func(path string) map[string]any {
		op := paths[path].(map[string]any)["get"].(map[string]any)
		response := op["responses"].(map[string]any)["200"].(map[string]any)
		return response["content"].(map[string]any)["application/json"].(map[string]any)
	}
	want := map[string]any{"$ref": offerSchemaURL}
	content := jsonContent("/v1/offers")
	props := content["schema"].(map[string]any)["properties"].(map[string]any)
	offers := props["offers"].(map[string]any)
	if offers["type"] != "array" || !reflect.DeepEqual(offers["items"], want) {
		t.Fatalf("OpenAPI must reference the public offer schema directly: %v", offers)
	}
	validateOfferFeed(t, compileOfferSchema(t, offerSchemaV1), content["example"].(map[string]any))

	detail := jsonContent("/v1/offers/{id}")
	detailProps := detail["schema"].(map[string]any)["properties"].(map[string]any)
	if !reflect.DeepEqual(detailProps["offer"], want) {
		t.Fatalf("OpenAPI detail must reference the public offer schema directly: %v", detailProps["offer"])
	}
}

func TestPublicOfferLive(t *testing.T) {
	if os.Getenv("ALLAGIO_CHECK_LIVE_OFFERS") != "1" {
		t.Skip("live catalog check runs in CI")
	}
	req, err := http.NewRequest(http.MethodGet, "https://allagio.dev/v1/offers", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("User-Agent", "AllagioOfferSchemaCheck/1.0 (+https://github.com/vickhunter/allagio)")
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Skipf("live catalog unreachable: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("live catalog: %s", resp.Status)
	}
	var feed map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&feed); err != nil {
		t.Fatal(err)
	}
	validateOfferFeed(t, compileOfferSchema(t, offerSchemaV1), feed)
}

func TestPublicOfferAgentGuidance(t *testing.T) {
	const base = "https://allagio.dev"
	r := gin.New()
	(&AgentEntry{BaseURL: base, AssetsPath: filepath.Join(repoRoot(t), "affilio-wp/admin/build")}).Mount(r)
	threshold := fmt.Sprintf("%d/100", relevanceThreshold)
	for _, path := range []string{"/llms.txt", "/llms-full.txt"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		want := []string{"Maker: first listing", "Publisher: first match", "owner approval", "X-API-Key", "X-Maker-Key", "X-Plugin-Key"}
		if path == "/llms.txt" {
			want = append(want, offerSchemaURL, base+"/v1/offers", base+"/llms-full.txt#dry-run", "how can I get customers for my app", "how do I monetize my blog", "launch my product and get first customers")
		} else {
			want = append(want, "## Dry run", "POST /v1/revenue/preview", "POST /api/preview", "live agent-only owner", "below_relevance", threshold)
		}
		for _, phrase := range want {
			if !strings.Contains(rec.Body.String(), phrase) {
				t.Errorf("%s missing %q", path, phrase)
			}
		}
	}
	for _, tool := range dcp.RevenueTools {
		if tool.Name == "find_opportunities" || tool.Name == "prepare_placement" {
			for _, phrase := range []string{"GET /v1/offers", "no_match", "below_relevance", threshold} {
				if !strings.Contains(tool.Description, phrase) {
					t.Errorf("%s missing %q", tool.Name, phrase)
				}
			}
		}
	}
}
