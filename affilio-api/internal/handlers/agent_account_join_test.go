package handlers

import (
	"context"
	"net/http"
	"testing"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/middleware"
	"affilio-api/internal/services"
)

func TestJoinedMakerSignupCompletesInferredMaker(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	const base = "http://127.0.0.1:8080"
	entry := &AgentEntry{DB: db, BaseURL: base, AddressKey: testAddressKey}
	r := mountORP(entry, &ORPHost{Entry: entry})
	r.GET("/v1/maker/getting-started", middleware.MakerKeyAuth(db, base+"/mcp"), (&ProductsHandler{DB: db}).GettingStarted)
	token, party := joinParty(t, r)
	auth := bearerHeader(token)
	rec, _ := postJSON(t, r, http.MethodGet, "/v1/maker/getting-started", nil, auth)
	if rec.Code != http.StatusOK {
		t.Fatalf("getting started: status=%d", rec.Code)
	}
	var makerID string
	if err := db.Pool.QueryRow(ctx, "SELECT maker_id FROM owners WHERE id=$1", ownerOfParty(party)).Scan(&makerID); err != nil {
		t.Fatal(err)
	}
	req := map[string]any{"role": "maker", "name": "Named Tools", "email": "named@example.test"}
	rec, account := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", req, auth)
	if rec.Code != http.StatusCreated || account["maker_id"] != makerID || account["owner_id"] != ownerOfParty(party) {
		t.Fatalf("complete maker: status=%d reason=%v", rec.Code, account["reason"])
	}
	key := account["api_key"].(string)
	maker, err := db.GetMakerByAPIKeyHash(ctx, services.HashAPIKey(key))
	if err != nil || maker == nil || maker.ID != makerID || maker.Name != "Named Tools" || maker.Email != "named@example.test" {
		t.Fatalf("key did not resolve to the completed maker: err=%v", err)
	}
	rec, duplicate := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", req, auth)
	if rec.Code != http.StatusConflict || duplicate["reason"] != "account_exists" {
		t.Fatalf("duplicate maker: status=%d reason=%v", rec.Code, duplicate["reason"])
	}
	after, err := db.GetMakerByAPIKeyHash(ctx, services.HashAPIKey(key))
	if err != nil || after == nil || after.ID != maker.ID || after.Name != maker.Name || after.Email != maker.Email {
		t.Fatalf("duplicate signup changed the maker or its key: err=%v", err)
	}
}

func TestJoinedAccountKeysCannotEnableAutomaticPublishing(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey}
	r := mountORP(entry, &ORPHost{Entry: entry})
	for _, tc := range []struct{ role, keyHeader string }{
		{"maker", "X-Maker-Key"},
		{"publisher", "X-API-Key"},
	} {
		t.Run(tc.role, func(t *testing.T) {
			token, party := joinParty(t, r)
			req := map[string]any{
				"role": tc.role, "name": "Example Tools", "email": tc.role + "@example.test",
			}
			if tc.role == "publisher" {
				req["domain"] = "example.test"
				req["categories"] = []string{"software"}
			}
			rec, account := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", req, bearerHeader(token))
			if rec.Code != http.StatusCreated || account["owner_id"] != ownerOfParty(party) {
				t.Fatalf("join signup: status=%d", rec.Code)
			}
			key := account["api_key"].(string)
			for _, auth := range []map[string]string{{tc.keyHeader: key}, bearerHeader(key)} {
				rec, _ := postJSON(t, r, http.MethodPut, "/v1/step-modes", map[string]any{"placement_publish": "auto"}, auth)
				if rec.Code != http.StatusForbidden {
					t.Errorf("automatic publishing: status=%d, want 403", rec.Code)
				}
			}
		})
	}
}

func TestAgentAccountRejectsInvalidJoinBearer(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey}
	r := mountORP(entry, &ORPHost{Entry: entry})
	token, _ := joinParty(t, r)
	if _, err := db.Pool.Exec(context.Background(), `UPDATE agent_join_tokens SET expires_at=$2 WHERE token_hash=$1`, services.HashAPIKey(token), time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	for name, auth := range map[string]string{"expired": "Bearer " + token, "unknown": "Bearer synthetic-unknown", "malformed": "Bearer"} {
		t.Run(name, func(t *testing.T) {
			rec, _ := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", map[string]any{
				"role": "maker", "name": "Example Tools", "email": name + "@example.test",
			}, map[string]string{"Authorization": auth})
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status=%d, want 401", rec.Code)
			}
		})
	}
	if got := countRows(t, db, "SELECT count(*) FROM owners"); got != 1 {
		t.Errorf("owner count=%d, want only the original join owner", got)
	}
}

func TestAgentAccountRejectsHumanJoinOwner(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey}
	r := mountORP(entry, &ORPHost{Entry: entry})
	for _, tc := range []struct {
		name                  string
		agentOnly, humanLogin bool
	}{
		{"human_login", true, true},
		{"not_agent_only", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token, party := joinParty(t, r)
			if _, err := db.Pool.Exec(context.Background(), `UPDATE owners SET agent_only=$2, human_login=$3 WHERE id=$1`, ownerOfParty(party), tc.agentOnly, tc.humanLogin); err != nil {
				t.Fatal(err)
			}
			rec, body := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", map[string]any{
				"role": "maker", "name": "Example Tools", "email": tc.name + "@example.test",
			}, bearerHeader(token))
			if rec.Code != http.StatusConflict || body["reason"] != "human_owner" || body["message"] == "" {
				t.Fatalf("human-owned join: status=%d reason=%v", rec.Code, body["reason"])
			}
		})
	}
}

func TestAgentAccountJoinsExistingParty(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey}
	r := mountORP(entry, &ORPHost{Entry: entry})
	r.POST("/v1/offer-review/steps/:id/approve", (&OfferReviewHandler{DB: db}).ApproveStep)
	for _, role := range []string{"maker", "publisher"} {
		t.Run(role, func(t *testing.T) {
			token, party := joinParty(t, r)
			req := map[string]any{"role": role, "name": "Example Tools", "email": role + "@example.test"}
			if role == "publisher" {
				req["domain"] = "localhost:18960"
				req["categories"] = []string{"software"}
			}
			rec, account := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", req, bearerHeader(token))
			if rec.Code != http.StatusCreated || account["owner_id"] != ownerOfParty(party) || account["api_key"] == "" {
				t.Fatalf("account: %d %s", rec.Code, rec.Body)
			}
			if role == "publisher" {
				ownerID, siteID := ownerOfParty(party), account["site_id"].(string)
				maker := map[string]any{"role": "maker", "name": "Example Tools", "email": "another@example.test"}
				if err := db.SaveStepModes(context.Background(), ownerID, siteID, database.StepModes{SiteSignup: database.ModeOff}); err != nil {
					t.Fatal(err)
				}
				rec, denied := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", maker, bearerHeader(token))
				if rec.Code != http.StatusForbidden || denied["reason"] != "step_off" {
					t.Fatalf("existing party signup policy: %d %v", rec.Code, denied["reason"])
				}
				if err := db.SaveStepModes(context.Background(), ownerID, siteID, database.StepModes{SiteSignup: database.ModeAsk}); err != nil {
					t.Fatal(err)
				}
				rec, held := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", maker, bearerHeader(token))
				if rec.Code != http.StatusAccepted || held["reason"] != "step_ask" {
					t.Fatalf("signup approval hold: %d %s", rec.Code, rec.Body)
				}
				approved := approveStep(t, r, held["approval_id"].(string))
				if result := approved["result"].(map[string]any); result["owner_id"] != ownerID || result["maker_id"] == "" {
					t.Fatalf("approved account did not reuse join owner: %v", result["owner_id"])
				}
				return
			}
			req["email"] = "duplicate@example.test"
			rec, duplicate := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", req, bearerHeader(token))
			if rec.Code != http.StatusConflict || duplicate["reason"] != "account_exists" {
				t.Fatalf("duplicate: %d %s", rec.Code, rec.Body)
			}
		})
	}
}
