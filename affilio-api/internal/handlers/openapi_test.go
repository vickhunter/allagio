package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// receiverPrefix maps receiver names to their mount prefix, per file. Gin
// group declarations are resolved by hand here; adding a file that registers
// routes means extending this table.
var openapiReceiverPrefix = map[string]map[string]string{
	"cmd/server/main.go": {
		"r": "", "v1": "/v1", "signals": "/v1/agent-signals", "secured": "/v1",
		"maker": "/v1/maker", "listings": "/v1/listings", "admin": "/v1/program-discovery",
		"offerAdmin": "/v1/offer-review", "checkAdmin": "/v1/check-reviews", "pageAdmin": "/v1/deal-pages", "payoutAdmin": "/v1/payout-batches",
		"catalogAdmin": "/admin/v1/catalog",
	},
	"internal/handlers/hosted_auth.go": {"public": "", "owner": "/owner", "r": ""},
	"internal/handlers/workspace.go": {
		"public": "", "owner": "/owner", "api": "/owner/api",
		"maker": "/owner/api", "publisher": "/owner/api", "review": "/owner/api/review",
	},
	"internal/handlers/demo.go":            {"public": ""},
	"internal/handlers/agent_entry.go":     {"r": ""},
	"internal/handlers/orp_host.go":        {"r": ""},
	"internal/handlers/orp_deal.go":        {"r": ""},
	"internal/handlers/orp_offer_board.go": {"r": ""},
	"internal/handlers/requests.go":        {"r": ""},
	"internal/handlers/slots.go":           {"r": ""},
	"internal/handlers/spaces.go":          {"r": ""},
	"internal/handlers/a2a.go":             {"r": ""},
}

// openapiExclusions: registered routes that are not part of the JSON API —
// HTML pages, markdown twins, static assets, HTML form posts, and tool-only
// endpoints. HEAD is skipped wholesale: it mirrors GET. Non-literal paths
// (constants, concat) are listed in openapiConstantRoutes instead.
var openapiExclusions = map[string]string{
	"Any /mcp":           "documented as POST /mcp",
	"POST /orp/monetize": "constant path — see openapiConstantRoutes",

	"GET /": "landing page (HTML)", "GET /agents": "landing page (HTML)", "GET /agents/": "landing page (HTML)",
	"GET /live": "landing page (HTML)", "GET /live/": "landing page (HTML)",
	"GET /trade": "landing page (HTML)", "GET /trade/": "landing page (HTML)",
	"GET /start": "landing page (HTML)", "GET /start/": "landing page (HTML)",
	"GET /try": "landing page (HTML)", "GET /try/": "landing page (HTML)",
	"GET /makers": "landing page (HTML)", "GET /makers/": "landing page (HTML)", "GET /makers/{slug}": "directory profile (HTML)", "GET /makers/{slug}/": "directory profile (HTML)",
	"GET /publishers": "landing page (HTML)", "GET /publishers/": "landing page (HTML)", "GET /publishers/setup": "landing page (HTML)", "GET /publishers/setup/": "landing page (HTML)", "GET /publishers/{slug}": "directory profile (HTML)", "GET /publishers/{slug}/": "directory profile (HTML)",
	"GET /deals": "finished deals (HTML)", "GET /deals/": "finished deals (HTML)", "GET /deals/{slug}": "finished deal (HTML)", "GET /deals/{slug}/": "finished deal (HTML)", "GET /deals.md": "markdown twin",
	"GET /protocol": "landing page (HTML)", "GET /protocol/": "landing page (HTML)",
	"GET /you": "landing page (HTML)", "GET /you/": "landing page (HTML)",
	"GET /use-cases": "landing page (HTML)", "GET /use-cases/": "landing page (HTML)",
	"GET /privacy": "legal page (HTML)", "GET /privacy/": "legal page (HTML)",
	"GET /terms": "legal page (HTML)", "GET /terms/": "legal page (HTML)",
	"GET /reference": "docs page (HTML)", "GET /reference/": "docs page (HTML)",
	"GET /marketplace": "landing page (HTML)", "GET /marketplace/": "landing page (HTML)",
	"GET /marketplace/{id}": "offer page (HTML)", "GET /marketplace/{id}/": "offer page (HTML)",
	"GET /docs":         "Scalar API reference (HTML)",
	"GET /support":      "support page (HTML)",
	"GET /claim/{code}": "claim page (HTML)", "POST /claim/{code}": "claim form post (HTML)",
	"GET /orp/approve/{id}": "human approval page (HTML)", "POST /orp/approve/{id}": "human approval form post (HTML)",
	"GET /orp/proof/{id}":                   "proof page (HTML)",
	"GET /orp/proof/{id}/test/{obligation}": "test proof fixture (HTML)",
	"GET /slot.js":                          "slot script",
	"GET /slots/{id}":                       "slot script reads the card",
	"POST /slots/{id}/seen/{card}":          "slot script reports a view",
	"GET /slots/{id}/open/{card}":           "slot redirect",
	"GET /device":                           "device page (HTML)", "POST /device": "device form post (HTML)",
	"GET /oauth/authorize": "consent page (HTML)",
	"GET /auth/login":      "sign-in page (HTML)", "GET /auth/callback": "sign-in callback", "GET /auth/provider": "sign-in redirect",
	"GET /auth/email": "sign-in code page (HTML)", "POST /auth/email": "sign-in form post (HTML)", "POST /auth/email/verify": "sign-in form post (HTML)", "POST /auth/email/again": "sign-in form post (HTML)",
	"GET /demo": "demo page (HTML)", "GET /demo/{page}": "demo page (HTML)", "POST /demo/operator": "demo form post (HTML)",
	"GET /owner": "dashboard page (HTML)", "GET /owner/connect-site": "dashboard page (HTML)", "GET /owner/placements/{id}": "dashboard page (HTML)", "GET /owner/products/{id}/connection": "dashboard page (HTML)",
	"POST /owner/accounts": "form post (HTML)", "POST /owner/authorize": "form post (HTML)", "POST /owner/connect-site": "form post (HTML)",
	"POST /owner/grants/{id}/revoke": "form post (HTML)", "POST /owner/human-approval": "form post (HTML)", "POST /owner/logout": "form post (HTML)",
	"POST /owner/digest": "form post (HTML)", "POST /owner/notify": "form post (HTML)", "POST /owner/offers/{id}/list": "form post (HTML)", "POST /owner/orp-payouts/{id}/answer": "form post (HTML)", "POST /owner/orp-payouts/{id}/sent": "form post (HTML)", "POST /owner/payout-wallets": "form post (HTML)",
	"POST /owner/payouts/{id}/confirm-received": "form post (HTML)", "POST /owner/placements/{id}/approve": "form post (HTML)", "POST /owner/placements/{id}/revoke": "form post (HTML)",
	"POST /owner/products/{id}/connection": "form post (HTML)", "POST /owner/products/{id}/listed": "form post (HTML)", "POST /owner/spaces/{id}/list": "form post (HTML)", "POST /owner/step-modes": "form post (HTML)",
	"POST /owner/telegram/code": "form post (HTML)", "POST /owner/telegram/unlink": "form post (HTML)",
	"GET /agents.md": "markdown twin", "GET /home.md": "markdown twin", "GET /makers.md": "markdown twin", "GET /privacy.md": "markdown twin",
	"GET /protocol.md": "markdown twin", "GET /publishers.md": "markdown twin", "GET /publishers/setup.md": "markdown twin", "GET /reference.md": "markdown twin",
	"GET /terms.md": "markdown twin", "GET /use-cases.md": "markdown twin", "GET /you.md": "markdown twin",
	"GET /about": "plain page (HTML)", "GET /about/": "plain page (HTML)", "GET /about.md": "markdown twin",
	"GET /answers/get-customers": "plain page (HTML)", "GET /answers/get-customers/": "plain page (HTML)", "GET /answers/get-customers.md": "markdown twin",
	"GET /answers/earn-from-content": "plain page (HTML)", "GET /answers/earn-from-content/": "plain page (HTML)", "GET /answers/earn-from-content.md": "markdown twin",
	"GET /answers/agent-deals": "plain page (HTML)", "GET /answers/agent-deals/": "plain page (HTML)", "GET /answers/agent-deals.md": "markdown twin",
	"GET /sitemap.xml": "sitemap (XML)", "GET /assets/": "static asset", "GET /downloads/": "static asset", "GET /pilot": "POC report file (config-gated)",
}

// openapiConstantRoutes: routes registered with non-literal paths — verified
// by hand, listed here so spec paths are not flagged as phantom.
var openapiConstantRoutes = map[string]string{
	"POST /orp/monetize": "MonetizationSuggestPath in monetization_suggest.go",
}

var openapiRoutePat = regexp.MustCompile(`([a-zA-Z_][a-zA-Z0-9_]*)\.(GET|POST|PUT|PATCH|DELETE|HEAD|Any)\("([^"]*)"`)

func openapiSpecOps(t *testing.T) map[string]bool {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(openapiDocument, &doc); err != nil {
		t.Fatalf("openapi.json is not valid JSON: %v", err)
	}
	paths, _ := doc["paths"].(map[string]any)
	ops := map[string]bool{}
	for path, item := range paths {
		obj, _ := item.(map[string]any)
		for method := range obj {
			ops[strings.ToUpper(method)+" "+path] = true
		}
	}
	return ops
}

func openapiCodeRoutes(t *testing.T) map[string]bool {
	t.Helper()
	root := "../.."
	routes := map[string]bool{}
	files := []string{filepath.Join(root, "cmd/server/main.go")}
	entries, err := filepath.Glob(filepath.Join(root, "internal/handlers/*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range entries {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		files = append(files, f)
	}
	for _, f := range files {
		rel, err := filepath.Rel(root, f)
		if err != nil {
			t.Fatal(err)
		}
		prefixes, tracked := openapiReceiverPrefix[rel]
		if !tracked {
			continue
		}
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range openapiRoutePat.FindAllSubmatch(body, -1) {
			recv, method, path := string(m[1]), string(m[2]), string(m[3])
			prefix, known := prefixes[recv]
			if !known {
				continue
			}
			full := prefix + path
			if full == "" {
				full = "/"
			}
			for strings.Contains(full, "//") {
				full = strings.ReplaceAll(full, "//", "/")
			}
			full = regexp.MustCompile(`:\w+`).ReplaceAllStringFunc(full, func(s string) string { return "{" + s[1:] + "}" })
			full = regexp.MustCompile(`\*\w+`).ReplaceAllStringFunc(full, func(s string) string { return "{" + s[1:] + "}" })
			routes[method+" "+full] = true
		}
	}
	return routes
}

func TestOpenAPICoverage(t *testing.T) {
	spec := openapiSpecOps(t)
	code := openapiCodeRoutes(t)
	for route := range code {
		method := strings.SplitN(route, " ", 2)[0]
		if method == "HEAD" {
			continue
		}
		if spec[route] || openapiExclusions[route] != "" || openapiConstantRoutes[route] != "" {
			continue
		}
		if method == "Any" {
			// Any registers every verb; the JSON surface is POST.
			_, path, _ := strings.Cut(route, " ")
			if spec["POST "+path] {
				continue
			}
		}
		t.Errorf("route %s is registered in code but missing from openapi.json (add it, or list it in openapiExclusions)", route)
	}
	for route := range spec {
		if code[route] {
			continue
		}
		method, path, _ := strings.Cut(route, " ")
		covered := openapiConstantRoutes[route] != "" || (method != "Any" && code["Any "+path])
		if !covered {
			t.Errorf("openapi.json documents %s but no code registers it (phantom route)", route)
		}
	}
}

func TestOpenAPIDocumentShape(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal(openapiDocument, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["openapi"] != "3.1.0" {
		t.Errorf("openapi version %v, want 3.1.0", doc["openapi"])
	}
	info, _ := doc["info"].(map[string]any)
	if info["title"] == "" || info["version"] == "" || info["description"] == "" {
		t.Error("info must carry title, version, description")
	}
	paths, _ := doc["paths"].(map[string]any)
	if len(paths) == 0 {
		t.Fatal("no paths")
	}
	schemes, _ := doc["components"].(map[string]any)["securitySchemes"].(map[string]any)
	for path, item := range paths {
		for method, raw := range item.(map[string]any) {
			op, _ := raw.(map[string]any)
			label := method + " " + path
			if op["summary"] == "" {
				t.Errorf("%s: missing summary", label)
			}
			if op["responses"] == nil {
				t.Errorf("%s: missing responses", label)
			}
			tags, _ := op["tags"].([]any)
			if len(tags) == 0 {
				t.Errorf("%s: missing tags", label)
			}
			sec, _ := op["security"].([]any)
			for _, s := range sec {
				for name := range s.(map[string]any) {
					if schemes[name] == nil {
						t.Errorf("%s: unknown security scheme %q", label, name)
					}
				}
			}
		}
	}
}

func TestOpenAPIOfferCategoryIsNullable(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal(openapiDocument, &doc); err != nil {
		t.Fatal(err)
	}
	paths := doc["paths"].(map[string]any)
	public := categorySchema(t, paths, "/v1/offers")
	if !reflect.DeepEqual(public["type"], []any{"string", "null"}) {
		t.Fatalf("GET /v1/offers category %#v", public)
	}
	market := paths["/v1/marketplace/offers"].(map[string]any)["get"].(map[string]any)
	params, _ := market["parameters"].([]any)
	found := false
	for _, raw := range params {
		param := raw.(map[string]any)
		if param["name"] == "category" && param["in"] == "query" {
			found = true
		}
	}
	if !found {
		t.Fatal("GET /v1/marketplace/offers has no category query param")
	}
	row := categorySchema(t, paths, "/v1/marketplace/offers")
	if row["nullable"] != true {
		t.Fatalf("marketplace category %#v", row)
	}
}

func categorySchema(t *testing.T, paths map[string]any, path string) map[string]any {
	t.Helper()
	op := paths[path].(map[string]any)["get"].(map[string]any)
	responses := op["responses"].(map[string]any)["200"].(map[string]any)
	content := responses["content"].(map[string]any)["application/json"].(map[string]any)
	schema := content["schema"].(map[string]any)
	offers := schema["properties"].(map[string]any)["offers"].(map[string]any)
	items := offers["items"].(map[string]any)
	if path == "/v1/offers" {
		if items["$ref"] != "{PUBLIC_BASE_URL}/schemas/offer/v1/offer.schema.json" {
			t.Fatalf("unexpected public offer schema: %v", items)
		}
		items = nil
		if err := json.Unmarshal(offerSchemaV1, &items); err != nil {
			t.Fatal(err)
		}
	}
	category, _ := items["properties"].(map[string]any)["category"].(map[string]any)
	if category == nil {
		t.Fatalf("%s offer row has no category", path)
	}
	return category
}

func TestOpenAPIServed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/openapi.json", ServeOpenAPI("https://allagio.example"))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("content-type %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "max-age=300") {
		t.Errorf("cache-control %q", cc)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("public CORS header missing")
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	servers := doc["servers"].([]any)
	if servers[0].(map[string]any)["url"] != "https://allagio.example" {
		t.Errorf("servers[0].url = %v, want substituted base", servers[0])
	}
}

func openapiOperation(t *testing.T, path, method string) map[string]any {
	t.Helper()
	var doc struct {
		Paths map[string]map[string]map[string]any
	}
	if err := json.Unmarshal(openapiDocument, &doc); err != nil {
		t.Fatal(err)
	}
	op := doc.Paths[path][method]
	if op == nil {
		t.Fatalf("missing %s %s", method, path)
	}
	return op
}

func openapiRequest(t *testing.T, path, method string) (map[string]any, *jsonschema.Schema) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(openapiDocument, &doc); err != nil {
		t.Fatal(err)
	}
	const url = "https://allagio.example/openapi.json"
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(url, doc); err != nil {
		t.Fatal(err)
	}
	pointer := "#/paths/" + strings.ReplaceAll(path, "/", "~1") + "/" + method + "/requestBody/content/application~1json/schema"
	schema, err := compiler.Compile(url + pointer)
	if err != nil {
		t.Fatal(err)
	}
	item := doc["paths"].(map[string]any)[path].(map[string]any)
	body := item[method].(map[string]any)["requestBody"].(map[string]any)
	media := body["content"].(map[string]any)["application/json"].(map[string]any)
	return media, schema
}

func checkOpenAPIEnvelope(t *testing.T, value any) orp.Message {
	t.Helper()
	msg, problem, ok := orp.ParseEnvelope(value)
	if !ok {
		t.Errorf("POST /orp: %s %s", problem.Field, problem.Message)
	}
	if err := orp.ValidateMessage(value); err != nil {
		t.Errorf("POST /orp/validate: %v", err)
	}
	return msg
}

func TestOpenAPIORPExamplesPassServerValidation(t *testing.T) {
	media, schema := openapiRequest(t, "/orp", "post")
	var messages []any
	if example, ok := media["example"]; ok {
		messages = append(messages, example)
	}
	examples, _ := media["examples"].(map[string]any)
	for _, example := range examples {
		messages = append(messages, example.(map[string]any)["value"])
	}
	hello := false
	for _, value := range messages {
		if err := schema.Validate(value); err != nil {
			t.Errorf("POST /orp schema: %v", err)
		}
		msg := checkOpenAPIEnvelope(t, value)
		if msg.Type == "hello" && msg.To == "" {
			hello = true
		}
	}
	if !hello {
		t.Error("POST /orp needs a hello example without a recipient")
	}
}

func TestOpenAPIOwnerWritesRequireSessionAndCSRF(t *testing.T) {
	var doc struct {
		Components struct {
			SecuritySchemes map[string]struct{ In, Name, Description string }
		}
		Paths map[string]map[string]struct{ Security []map[string][]string }
	}
	if err := json.Unmarshal(openapiDocument, &doc); err != nil {
		t.Fatal(err)
	}
	cookie := doc.Components.SecuritySchemes["cookieAuth"]
	if cookie.In != "cookie" || cookie.Name != ownerCookieName("https://allagio.example") || !strings.Contains(cookie.Description, ownerCookieName("http://localhost")) {
		t.Errorf("owner cookie: %+v", cookie)
	}
	csrf := doc.Components.SecuritySchemes["csrfToken"]
	if csrf.In != "header" || csrf.Name != "X-CSRF-Token" || !strings.Contains(csrf.Description, "Origin") {
		t.Errorf("owner write headers: %+v", csrf)
	}
	for path, methods := range doc.Paths {
		if !strings.HasPrefix(path, "/owner/api/") {
			continue
		}
		for method, op := range methods {
			if len(op.Security) != 1 || op.Security[0]["cookieAuth"] == nil || (op.Security[0]["csrfToken"] != nil) != (method != "get") {
				t.Fatalf("%s %s security: %v", method, path, op.Security)
			}
		}
	}
}

func TestOpenAPIMonetizeRequiresBearerAndText(t *testing.T) {
	op := openapiOperation(t, "/orp/monetize", "post")
	if !reflect.DeepEqual(op["security"], []any{map[string]any{"bearerAuth": []any{}}}) {
		t.Errorf("security: %v", op["security"])
	}
	media, schema := openapiRequest(t, "/orp/monetize", "post")
	if _, _, problem, ok := parseMonetization(media["example"]); !ok {
		t.Errorf("monetize example: %s %s", problem.Field, problem.Message)
	}
	if err := schema.Validate(media["example"]); err != nil {
		t.Error(err)
	}
	if schema.Validate(map[string]any{"url": "https://notes.example"}) == nil {
		t.Error("monetize must take text and reject a URL alone")
	}
}

func TestOpenAPIDirectoryExamplesPassListingChecks(t *testing.T) {
	for _, path := range []string{"/v1/listing/{kind}", "/owner/api/listing/{kind}"} {
		media, schema := openapiRequest(t, path, "put")
		examples, _ := media["examples"].(map[string]any)
		for _, kind := range []string{"maker", "publisher"} {
			example, _ := examples[kind].(map[string]any)
			if err := schema.Validate(example["value"]); err != nil {
				t.Errorf("%s %s: %v", path, kind, err)
			}
			if _, err := directoryText(rawJSON(example["value"]), kind); err != nil {
				t.Errorf("%s %s: %v", path, kind, err)
			}
		}
	}
}

func TestOpenAPIOwnerAnswerRequiresOnePlaceAndCompensation(t *testing.T) {
	_, schema := openapiRequest(t, "/owner/api/marketplace/requests/{id}/answers", "post")
	for _, test := range []struct {
		body  string
		valid bool
	}{
		{`{"publish_on":"2030-01-01","space":"space_1","return":"A mention"}`, true},
		{`{"publish_on":"2030-01-01","space":"space_1","price":{"amount_minor":1000,"currency":"USD"}}`, true},
		{`{"publish_on":"2030-01-01","place":{"kind":"newsletter.issue","title":"Weekly"},"price":{"amount_minor":1000,"currency":"USD"},"return":"A mention"}`, true},
		{`{"publish_on":"2030-01-01","space":"space_1"}`, false},
		{`{"publish_on":"2030-01-01","return":"A mention"}`, false},
		{`{"publish_on":"2030-01-01","space":"space_1","place":{"kind":"newsletter.issue","title":"Weekly"},"return":"A mention"}`, false},
		{`{"space":"space_1","return":"A mention"}`, false},
	} {
		var value any
		if err := json.Unmarshal([]byte(test.body), &value); err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(value); (err == nil) != test.valid {
			t.Errorf("%s: want valid %t, got %v", test.body, test.valid, err)
		}
	}
}

func TestOpenAPIRequestAnswersDistinguishSamePartyFromSameAccount(t *testing.T) {
	op := openapiOperation(t, "/v1/requests/{id}/answers", "post")
	responses := op["responses"].(map[string]any)
	for status, want := range map[string]string{"404": "same party", "403": "another party on the same account"} {
		description := responses[status].(map[string]any)["description"].(string)
		if !strings.Contains(strings.ToLower(description), want) {
			t.Errorf("%s should mention %s, got %q", status, want, description)
		}
	}
}

func TestOpenAPIEnvelopeRequiresFieldsByMessageType(t *testing.T) {
	_, schema := openapiRequest(t, "/orp", "post")
	for _, tc := range []struct {
		kind, field string
		body        map[string]any
	}{
		{"hello", "body", map[string]any{"versions": []any{"0.3"}}},
		{"request", "to", map[string]any{"space": "space_1"}},
		{"execute", "deal", map[string]any{"obligation": "place"}},
	} {
		msg := orpEnvelope(tc.kind, "message_1", "orp:host.example/party", tc.body)
		switch tc.field {
		case "to":
			msg["to"] = "orp:host.example/other"
		case "deal":
			msg["deal"] = "deal_1"
		}
		if err := schema.Validate(msg); err != nil {
			t.Errorf("%s with %s: %v", tc.kind, tc.field, err)
		}
		delete(msg, tc.field)
		if schema.Validate(msg) == nil {
			t.Errorf("%s must require %s", tc.kind, tc.field)
		}
	}
}

func TestOpenAPIJoinExamplePassesJoinChecks(t *testing.T) {
	media, schema := openapiRequest(t, "/orp/join", "post")
	if err := schema.Validate(media["example"]); err != nil {
		t.Error(err)
	}
	if _, failures := orp.CollectJoin(media["example"], ""); len(failures) > 0 {
		t.Errorf("POST /orp/join: %v", failures)
	}
}

func TestOpenAPIA2AExampleCarriesValidORPMessage(t *testing.T) {
	media, schema := openapiRequest(t, "/a2a", "post")
	if err := schema.Validate(media["example"]); err != nil {
		t.Error(err)
	}
	var task struct{ Params sendParams }
	if err := json.Unmarshal(rawJSON(media["example"]), &task); err != nil {
		t.Fatal(err)
	}
	parts := task.Params.Message.Parts
	if len(parts) != 1 || parts[0].Type != "data" {
		t.Fatal("tasks/send needs an ORP data part")
	}
	checkOpenAPIEnvelope(t, parts[0].Data)
}
