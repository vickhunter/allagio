package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"affilio-api/internal/database"
)

func TestJoinedSignupApprovalResultBelongsToRequester(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey}
	r := mountORP(entry, &ORPHost{Entry: entry})
	r.POST("/v1/offer-review/steps/:id/approve", (&OfferReviewHandler{DB: db}).ApproveStep)
	gate, approvalOwner := joinParty(t, r)
	requester, party := joinParty(t, r)
	const email = "approval-owner@example.test"
	if _, err := db.Pool.Exec(context.Background(), `UPDATE owners SET email=$2 WHERE id=$1`, ownerOfParty(approvalOwner), email); err != nil {
		t.Fatal(err)
	}
	rec, held := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", map[string]any{
		"role": "maker", "name": "Example Tools", "email": email,
	}, bearerHeader(requester))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("signup hold: status=%d", rec.Code)
	}
	id := held["approval_id"].(string)
	approveStep(t, r, id)
	path := "/v1/step-approvals/" + id
	rec, body := postJSON(t, r, http.MethodGet, path, nil, bearerHeader(requester))
	result, _ := body["result"].(map[string]any)
	if rec.Code != http.StatusOK || result["owner_id"] != ownerOfParty(party) || result["api_key"] == nil || result["api_key"] == "" {
		t.Errorf("requester did not receive its approved account: status=%d", rec.Code)
	}
	rec, body = postJSON(t, r, http.MethodGet, path, nil, bearerHeader(gate))
	if rec.Code != http.StatusOK || body["status"] != "approved" || body["result"] != nil {
		t.Errorf("approval gate should see status but not another owner's credentials: status=%d", rec.Code)
	}
	other, _ := joinParty(t, r)
	rec, _ = postJSON(t, r, http.MethodGet, path, nil, bearerHeader(other))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unrelated owner: status=%d", rec.Code)
	}
}

func TestApprovedPublisherSignupKeepsDiscoveryTopics(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey}
	r := mountORP(entry, &ORPHost{Entry: entry})
	r.POST("/v1/offer-review/steps/:id/approve", (&OfferReviewHandler{DB: db}).ApproveStep)
	token, party := joinParty(t, r)
	ownerID := ownerOfParty(party)
	if err := db.SaveStepModes(context.Background(), ownerID, "", database.StepModes{SiteSignup: database.ModeAsk}); err != nil {
		t.Fatal(err)
	}
	rec, held := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", map[string]any{
		"role": "publisher", "name": "Example Developer Notes", "email": "publisher@example.test",
		"domain": "notes.example.test", "categories": []string{"developer.tools", "hosting"},
	}, bearerHeader(token))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("signup hold: status=%d", rec.Code)
	}
	approveStep(t, r, held["approval_id"].(string))
	spaces, err := db.ListORPSpacesForDiscovery(context.Background(), 10, true)
	if err != nil || len(spaces) != 1 || spaces[0].OwnerID != ownerID || spaces[0].Party != party || spaces[0].Listed {
		t.Fatalf("expected one pending space for the join party: count=%d err=%v", len(spaces), err)
	}
	var space struct{ Topics []string }
	if err := json.Unmarshal(spaces[0].Space, &space); err != nil || len(space.Topics) != 2 || space.Topics[0] != "developer.tools" || space.Topics[1] != "hosting" {
		t.Fatalf("space topics=%v err=%v", space.Topics, err)
	}
}
