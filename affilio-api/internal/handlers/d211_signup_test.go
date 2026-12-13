package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"affilio-api/internal/config"
	"affilio-api/internal/database"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
)

func d211Router(db *database.DB, hosted bool) (*HostedHandler, *gin.Engine) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := &HostedHandler{DB: db, BaseURL: "http://127.0.0.1"}
	entry := &AgentEntry{DB: db, BaseURL: h.BaseURL, AddressKey: testAddressKey, ClaimsCheck: config.ClaimsOffLocal}
	if hosted {
		h.Mount(r)
		entry.Owner = h.RequireOwnerSession
	} else {
		InstallSlashRedirect(r)
	}
	entry.Mount(r)
	(&ORPHost{Entry: entry}).Mount(r)
	r.POST("/v1/sites/register", (&SitesHandler{DB: db}).Register)
	return h, r
}

func requireD211Error(t *testing.T, rec *httptest.ResponseRecorder, body map[string]any, status int, code string) {
	t.Helper()
	if rec.Code != status || !strings.Contains(rec.Header().Get("Content-Type"), "json") ||
		body["code"] != code || body["next"] != "POST /orp/join" || body["docs"] != "/llms.txt" ||
		rec.Header().Get("Link") != `</llms.txt>; rel="alternate"; type="text/markdown"` {
		t.Fatalf("wrong recovery response: %d, %v", rec.Code, rec.Header())
	}
}

func TestD211SignupRecoveryErrors(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	_, hosted := d211Router(db, true)
	_, apiOnly := d211Router(db, false)
	const presented = "do-not-reflect-this-input"
	for _, tc := range []struct {
		method, path, oldError string
		status                 int
		payload                any
		headers                map[string]string
	}{
		{"POST", "/v1/agent-tokens", "role is not chosen here", 400, gin.H{"role": presented}, nil},
		{"GET", "/v1/agent-tokens", "invalid or expired bearer token", 401, nil, bearerHeader(presented)},
		{"POST", "/v1/agent-tokens/revoke", "invalid bearer token", 401, nil, bearerHeader(presented)},
		{"POST", "/v1/agent-tokens/missing/revoke", "invalid or expired bearer token", 401, nil, bearerHeader(presented)},
		{"POST", "/v1/sites/register", "invalid payload", 400, presented, nil},
		{"GET", "/v1/setup/settings", "", 401, nil, nil},
		{"GET", "/v1/setup/settings", "", 401, nil, bearerHeader(presented)},
		{"GET", "/v1/setup/settings", "invalid api key", 401, nil, map[string]string{"X-API-Key": presented}},
		{"GET", "/v1/setup/settings", "invalid maker key", 401, nil, map[string]string{"X-Maker-Key": presented}},
		{"PUT", "/v1/setup/settings", "", 401, gin.H{}, nil},
		{"PUT", "/v1/setup/settings", "setup is saved from a signed-in dashboard session", 403, gin.H{}, bearerHeader(presented)},
		{"GET", "/v1/setup/unknown", "not found", 404, nil, nil},
		{"POST", "/v1/" + presented, "not found", 404, nil, bearerHeader(presented)},
		{"GET", "/orp/" + presented, "not found", 404, nil, bearerHeader(presented)},
		{"GET", "/orp/" + presented + ".md", "not found", 404, nil, nil},
	} {
		t.Run(tc.method+" "+tc.path+"/"+tc.oldError, func(t *testing.T) {
			for _, router := range []*gin.Engine{hosted, apiOnly} {
				rec, body := postJSON(t, router, tc.method, tc.path, tc.payload, tc.headers)
				requireD211Error(t, rec, body, tc.status, "dev.allagio.use-orp-join")
				want := tc.oldError
				if want == "" {
					want = "sign in required"
					if router == hosted {
						want = "sign in at /auth/login"
					}
				}
				if len(body) != 4 || body["error"] != want || strings.Contains(rec.Body.String(), presented) {
					t.Fatal("old error was not preserved or response exposed unexpected fields/input")
				}
			}
		})
	}
	for _, accept := range []string{"application/json, text/html", "application/json", "*/*", ""} {
		t.Run("Accept="+accept, func(t *testing.T) {
			headers := map[string]string{"Accept": accept}
			if accept == "application/json" {
				headers["Sec-Fetch-Mode"] = "cors"
			}
			if accept == "" {
				delete(headers, "Accept")
			}
			rec, body := postJSON(t, hosted, http.MethodGet, "/v1/setup/settings", nil, headers)
			if accept == "application/json, text/html" {
				if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/auth/login?return_to=%2Fv1%2Fsetup%2Fsettings" {
					t.Fatal("signed-out browser redirect changed")
				}
				return
			}
			requireD211Error(t, rec, body, http.StatusUnauthorized, "dev.allagio.use-orp-join")
			if body["error"] != "sign in at /auth/login" || rec.Header().Get("Location") != "" {
				t.Fatal("non-browser setup must not redirect to login")
			}
		})
	}
	site := createTestSite(t, db, "d211-site-key", "d211.example", "D211")
	if _, err := db.CreateAgentAccess(context.Background(), site, services.HashAPIKey(presented)); err != nil {
		t.Fatal(err)
	}
	rec, body := postJSON(t, hosted, http.MethodGet, "/v1/setup/settings", nil, map[string]string{"X-API-Key": presented})
	requireD211Error(t, rec, body, http.StatusForbidden, "dev.allagio.use-orp-join")
	if len(body) != 4 || body["error"] != "agent key is not authorized for this action" ||
		strings.Contains(rec.Body.String(), presented) || strings.Contains(rec.Body.String(), site) {
		t.Fatal("setup scope failure changed or exposed credential/site data")
	}
}

func TestD211ValidSignupAndSetupResponses(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	h, r := d211Router(db, true)
	rec, body := postJSON(t, r, http.MethodPost, "/v1/agent-tokens", gin.H{}, nil)
	legacy := assertJoinIssued(t, rec, body)
	if len(body) != 10 || body["owner_id"] == "" || body["token_id"] == "" || body["party"] == "" {
		t.Fatal("legacy token success shape changed")
	}
	rec, body = postJSON(t, r, http.MethodGet, "/v1/agent-tokens", nil, bearerHeader(legacy))
	if rec.Code != http.StatusOK || body["tokens"] == nil || body["next"] != nil {
		t.Fatal("legacy token listing changed")
	}
	for _, tc := range []struct {
		method, oldError string
		status           int
	}{
		{http.MethodGet, "sign in at /auth/login", http.StatusUnauthorized},
		{http.MethodPut, "setup is saved from a signed-in dashboard session", http.StatusForbidden},
	} {
		headers := bearerHeader(legacy)
		headers["Accept"] = "text/html"
		rec, body = postJSON(t, r, tc.method, "/v1/setup/settings", nil, headers)
		requireD211Error(t, rec, body, tc.status, "dev.allagio.use-orp-join")
		if len(body) != 4 || body["error"] != tc.oldError || strings.Contains(rec.Body.String(), legacy) {
			t.Fatal("join bearer setup failure changed or exposed credential data")
		}
	}
	rec, body = postJSON(t, r, http.MethodPost, "/v1/sites/register", gin.H{"domain": "example.com"}, nil)
	if rec.Code != http.StatusOK || body["api_key"] == nil || body["site_id"] == nil || body["verification_token"] == nil || body["next"] != nil {
		t.Fatal("plugin registration success changed")
	}
	owner, cookie := testOwnerSession(t, h, "d211-owner", "owner@example.com")
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		rec, body = serveOwner(t, r, h, cookie, owner.CSRF, method, "/v1/setup/settings", gin.H{
			"role": "publisher", "install_path": "cli", "mode": "manual", "mode_shown": "manual",
		})
		if rec.Code != http.StatusOK || body["role"] != "publisher" || body["next"] != nil {
			t.Fatalf("signed-in setup %s changed: %d", method, rec.Code)
		}
	}
}

func TestD211DomainGuidancePreservesSignupValidation(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	_, r := d211Router(db, true)
	// These are the pre-D-211 registration outcomes. ORP join refuses both
	// fields for every row, regardless of whether the address is public.
	for _, tc := range []struct {
		host             string
		domainOK, siteOK bool
	}{
		{"example.com", true, true},
		{"example.com:8443", true, true},
		{"localhost", true, true},
		{"127.0.0.2", true, true},
		{"[::1]", false, false},
		{"10.0.0.1", true, true},
		{"172.16.0.1", true, true},
		{"192.168.0.1", true, true},
		{"169.254.1.1", true, true},
		{"8.8.8.8", true, true},
		{"lan.local", true, true},
		{"lan.internal", true, true},
		{"lan.test", true, true},
		{"intranet", false, false},
		{"bad..example", false, false},
		{"example.com:0", false, false},
		{"invalid-<tag>", false, false},
	} {
		for _, field := range []string{"domain", "site_url"} {
			t.Run(field+"/"+tc.host, func(t *testing.T) {
				value, accepted := tc.host, tc.domainOK
				if field == "site_url" {
					value, accepted = "https://"+tc.host+"/blog", tc.siteOK
				}
				payload := gin.H{field: value}
				rec, body := postJSON(t, r, http.MethodPost, "/v1/sites/register", payload, nil)
				if accepted {
					if rec.Code != http.StatusOK || body["hint"] != nil {
						t.Fatalf("registration no longer accepts the domain: %d", rec.Code)
					}
				} else {
					requireD211Error(t, rec, body, http.StatusBadRequest, "dev.allagio.public-domain-required")
					requireD211DomainHint(t, body)
					if len(body) != 5 || body["error"] != "valid domain is required" {
						t.Fatal("registration failure changed its old error")
					}
				}
				rec, body = postJSON(t, r, http.MethodPost, "/orp/join", payload, nil)
				requireD211Error(t, rec, body, http.StatusBadRequest, "dev.allagio.public-domain-required")
				requireD211DomainHint(t, body)
				if body["errors"] == nil || body["token"] != nil || body["party"] != nil || strings.Contains(rec.Body.String(), tc.host) && tc.host != "example.com" {
					t.Fatal("ORP failure must keep its protocol errors and not echo the address")
				}
			})
		}
	}
	joinParty(t, r)
}

func TestD211RegisterLocalServiceURLForms(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	_, r := d211Router(db, true)
	for _, tc := range []struct {
		name, field, value string
		status             int
	}{
		{"site_url", "site_url", "http://127.0.0.1:18868", http.StatusOK},
		{"domain_host_port", "domain", "127.0.0.1:18868", http.StatusOK},
		{"domain_url", "domain", "http://127.0.0.1:18868", http.StatusOK},
		{"rejected_site_url", "site_url", "http://127.0.0.1:65536", http.StatusBadRequest},
		{"rejected_domain_host_port", "domain", "127.0.0.1:65536", http.StatusBadRequest},
		{"rejected_domain_url", "domain", "http://[::1]:18868", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec, body := postJSON(t, r, http.MethodPost, "/v1/sites/register", gin.H{tc.field: tc.value}, nil)
			if rec.Code != tc.status {
				t.Fatalf("register %s: got %d, want %d", tc.name, rec.Code, tc.status)
			}
			if tc.status == http.StatusOK {
				if body["site_id"] == nil || body["code"] != nil || body["hint"] != nil {
					t.Fatal("expected unchanged registration success")
				}
				return
			}
			requireD211Error(t, rec, body, tc.status, "dev.allagio.public-domain-required")
			requireD211DomainHint(t, body)
			if body["error"] != "valid domain is required" || strings.Contains(rec.Body.String(), tc.value) {
				t.Fatal("registration must retain its old error without echoing the input")
			}
		})
	}
}

func TestD211JoinRejectsSiteFieldsWithGuidance(t *testing.T) {
	_, r := d211Router(nil, true)
	for _, tc := range []struct {
		field, address, oldErrorCode string
	}{
		{"domain", "127.0.0.1:18868", "join_personal"},
		{"domain", "http://127.0.0.1:18868", "join_personal"},
		{"site_url", "http://127.0.0.1:18868", "join_unknown_field"},
		{"site", "http://127.0.0.1:18868", "join_unknown_field"},
		{"site_domain", "office.internal", "join_unknown_field"},
		{"url", "http://192.168.1.5", "join_unknown_field"},
		{"website", "http://localhost", "join_personal"},
		{"website_url", "https://printer.local", "join_unknown_field"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			payload := gin.H{tc.field: tc.address}
			if tc.field == "site" {
				payload[tc.field] = gin.H{"url": tc.address}
			}
			rec, body := postJSON(t, r, http.MethodPost, "/orp/join", payload, nil)
			requireD211Error(t, rec, body, http.StatusBadRequest, "dev.allagio.public-domain-required")
			requireD211DomainHint(t, body)
			if !strings.Contains(rec.Body.String(), `"code":"`+tc.oldErrorCode+`"`) ||
				body["token"] != nil || body["party"] != nil || strings.Contains(rec.Body.String(), tc.address) {
				t.Fatal("join must retain its protocol error without exposing the address or credentials")
			}
		})
	}
	rec, body := postJSON(t, r, http.MethodPost, "/orp/join", gin.H{"email": "example@example.com"}, nil)
	if rec.Code != http.StatusBadRequest || body["code"] != nil || body["hint"] != nil {
		t.Fatal("unrelated join errors must not get site guidance")
	}
}

func requireD211DomainHint(t *testing.T, body map[string]any) {
	t.Helper()
	hint, _ := body["hint"].(string)
	for _, want := range []string{"public domain", "example.com", "POST /orp/join with {}", "test mode"} {
		if !strings.Contains(hint, want) || len(hint) > 250 {
			t.Fatalf("invalid domain guidance: missing %q or too long", want)
		}
	}
}

func TestD211AgentRecoversFromWrongEndpoint(t *testing.T) {
	var r *gin.Engine
	var rec *httptest.ResponseRecorder
	var body map[string]any
	steps := map[string]func(){
		"Given a local test-mode host": func() {
			db, cleanup := setupTestDB(t)
			t.Cleanup(cleanup)
			_, r = d211Router(db, true)
		},
		"When the agent requests setup settings without credentials": func() {
			rec, body = postJSON(t, r, http.MethodGet, "/v1/setup/settings", nil, nil)
		},
		"Then the JSON error points to POST /orp/join and /llms.txt": func() {
			requireD211Error(t, rec, body, http.StatusUnauthorized, "dev.allagio.use-orp-join")
		},
		"And the agent follows the next step with an empty JSON object and joins": func() {
			method, path, ok := strings.Cut(body["next"].(string), " ")
			if !ok {
				t.Fatal("next has no method")
			}
			rec, body = postJSON(t, r, method, path, gin.H{}, nil)
			if rec.Code != http.StatusCreated || body["token"] == nil || body["party"] == nil {
				t.Fatalf("join failed: %d", rec.Code)
			}
		},
	}
	for _, step := range orpFeatureSteps(t, "d201", "agent-discovery.feature", "agent hits a wrong endpoint and is pointed to /orp/join") {
		run, ok := steps[step]
		if !ok {
			t.Fatalf("no step for %q", step)
		}
		run()
	}
}
