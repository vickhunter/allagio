package handlers

import (
	"context"
	"net/http"
	"testing"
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
