package handlers

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"affilio-api/internal/entry"
)

func waitingFor(t *testing.T, h *HostedHandler, r http.Handler, cookie *http.Cookie, csrf, id string) map[string]any {
	t.Helper()
	rec := ownerJSON(t, h, r, cookie, csrf, http.MethodGet, "/owner/api/approvals", nil)
	body, err := decodeObject(rec.Body.Bytes())
	if err != nil || rec.Code != http.StatusOK {
		t.Fatalf("approvals: %d %s", rec.Code, rec.Body.String())
	}
	items, _ := body["approvals"].([]any)
	for _, raw := range items {
		if item := raw.(map[string]any); item["id"] == id {
			return item
		}
	}
	return nil
}

func answer(t *testing.T, h *HostedHandler, r http.Handler, cookie *http.Cookie, csrf, id, verb string, hash any) (int, string) {
	t.Helper()
	rec := ownerJSON(t, h, r, cookie, csrf, http.MethodPost, "/owner/api/approvals/"+id+"/"+verb, map[string]any{"terms_hash": hash})
	return rec.Code, rec.Body.String()
}

func ownerApproveStep(t *testing.T, h *HostedHandler, r http.Handler, cookie *http.Cookie, csrf, id string) map[string]any {
	t.Helper()
	rec, body := postJSON(t, r, http.MethodPost, "/v1/offer-review/steps/"+id+"/approve", map[string]any{}, map[string]string{"X-Admin-Key": "test-admin"})
	if rec.Code != http.StatusForbidden || body["reason"] != "owner_approval" {
		t.Fatalf("the operator answered for a person: %d %s", rec.Code, rec.Body.String())
	}
	item := waitingFor(t, h, r, cookie, csrf, id)
	if item == nil || item["kind"] != "step" {
		t.Fatalf("question %s is not in the owner's list: %v", id, item)
	}
	if code, out := answer(t, h, r, cookie, csrf, id, "approve", item["terms_hash"]); code != http.StatusOK {
		t.Fatalf("owner approve: %d %s", code, out)
	}
	row, err := h.DB.GetStepApproval(context.Background(), id)
	if err != nil || row.Status != "approved" {
		t.Fatalf("answered step: %+v %v", row, err)
	}
	return approvalView(row)
}

func TestOwnerAnswersAsksFromOutsideDeals(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	h, r := newStepModeRouter(db, entry.LiveClaimChecker{})
	owner, cookie := testOwnerSession(t, h, "owner-steps", "owner-steps@example.com")
	other, otherCookie := testOwnerSession(t, h, "other-steps", "other-steps@example.com")
	siteID := createTestSite(t, db, "owner-steps-key", "owner-steps.example", "Steps Blog")
	if _, err := db.Pool.Exec(context.Background(), `UPDATE owners SET site_id=$2 WHERE id=$1`, owner.ID, siteID); err != nil {
		t.Fatal(err)
	}
	_, offerID := seedListedOffer(t, db, "owner-steps-maker", "owner-steps-maker@example.com", "CodeLens")
	key := map[string]string{"X-API-Key": "owner-steps-key"}
	putStepModes(t, r, "owner-steps-key", map[string]any{"link_change": "ask"})
	ask := func() string {
		t.Helper()
		rec, body := postJSON(t, r, http.MethodPost, "/v1/marketplace/offers/"+offerID+"/join", map[string]any{}, key)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("ask: %d %s", rec.Code, rec.Body.String())
		}
		return body["approval_id"].(string)
	}
	campaigns := func() int {
		return countRows(t, db, `SELECT COUNT(*) FROM campaigns WHERE site_id=$1`, siteID)
	}

	refused := ask()
	item := waitingFor(t, h, r, cookie, owner.CSRF, refused)
	if item == nil || item["step"] != "link_change" || item["title"] != "Link change: CodeLens" {
		t.Fatalf("listed question: %v", item)
	}
	if waitingFor(t, h, r, otherCookie, other.CSRF, refused) != nil {
		t.Fatal("another owner sees the question")
	}
	if code, out := answer(t, h, r, otherCookie, other.CSRF, refused, "approve", item["terms_hash"]); code != http.StatusNotFound {
		t.Fatalf("another owner answered: %d %s", code, out)
	}
	if code, out := answer(t, h, r, cookie, owner.CSRF, refused, "approve", "sha256:old"); code != http.StatusConflict {
		t.Fatalf("approved something else: %d %s", code, out)
	}
	rec, queue := postJSON(t, r, http.MethodGet, "/v1/offer-review/queue", nil, map[string]string{"X-Admin-Key": "test-admin"})
	if waiting, _ := queue["step_approvals"].([]any); rec.Code != http.StatusOK || len(waiting) != 0 {
		t.Fatalf("the operator sees a person's question: %d %v", rec.Code, queue)
	}
	if code, out := answer(t, h, r, cookie, owner.CSRF, refused, "decline", nil); code != http.StatusOK {
		t.Fatalf("decline: %d %s", code, out)
	}
	poll, view := postJSON(t, r, http.MethodGet, "/v1/step-approvals/"+refused, nil, key)
	if poll.Code != http.StatusOK || view["status"] != "rejected" || campaigns() != 0 {
		t.Fatalf("declined: %d %v", poll.Code, view)
	}

	failing := ask()
	hash := waitingFor(t, h, r, cookie, owner.CSRF, failing)["terms_hash"]
	setPayload := func(offer string) {
		t.Helper()
		if _, err := db.Pool.Exec(context.Background(), `UPDATE agent_step_approvals SET payload=jsonb_build_object('offer_id',$2::text) WHERE id=$1`, failing, offer); err != nil {
			t.Fatal(err)
		}
	}
	setPayload("00000000-0000-0000-0000-000000000000")
	broken := waitingFor(t, h, r, cookie, owner.CSRF, failing)["terms_hash"]
	if code, out := answer(t, h, r, cookie, owner.CSRF, failing, "approve", broken); code != http.StatusConflict {
		t.Fatalf("failed action: %d %s", code, out)
	}
	setPayload(offerID)
	if again := waitingFor(t, h, r, cookie, owner.CSRF, failing); again == nil || again["terms_hash"] != hash {
		t.Fatalf("a failed action lost the question: %v", again)
	}

	var wg sync.WaitGroup
	codes := make([]int, 4)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = answer(t, h, r, cookie, owner.CSRF, failing, "approve", hash)
		}()
	}
	wg.Wait()
	yes := 0
	for _, code := range codes {
		if code == http.StatusOK {
			yes++
		}
	}
	if yes != 1 || campaigns() != 1 {
		t.Fatalf("one yes ran %d times, codes %v", campaigns(), codes)
	}
}

func TestOwnerAnswersPlacementsFromTheList(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	h, r := newStepModeRouter(db, entry.LiveClaimChecker{})
	owner, cookie := testOwnerSession(t, h, "owner-places", "owner-places@example.com")
	siteID := createTestSite(t, db, "owner-places-key", "owner-places.example", "Places Blog")
	if _, err := db.Pool.Exec(context.Background(), `UPDATE owners SET site_id=$2 WHERE id=$1`, owner.ID, siteID); err != nil {
		t.Fatal(err)
	}
	verifySite(t, db, siteID, "owner-places.example")
	_, offerID := seedListedOffer(t, db, "owner-places-maker", "owner-places-maker@example.com", "CodeLens")
	putStepModes(t, r, "owner-places-key", map[string]any{"placement_publish": "ask"})
	for i, test := range []struct{ verb, status string }{{"approve", "approved"}, {"decline", "revoked"}} {
		surface := "https://owner-places.example/posts/" + test.verb
		rec, body := preparePlacement(t, r, "owner-places-key", offerID, surface, i+1)
		if rec.Code != http.StatusCreated {
			t.Fatalf("prepare: %d %s", rec.Code, rec.Body.String())
		}
		id := placementBody(t, body)["id"].(string)
		item := waitingFor(t, h, r, cookie, owner.CSRF, id)
		if item == nil || item["kind"] != "placement" || item["title"] != "Placement: CodeLens" || item["terms"].(map[string]any)["copy"] != stepCopy {
			t.Fatalf("listed placement: %v", item)
		}
		if code, out := answer(t, h, r, cookie, owner.CSRF, id, test.verb, item["terms_hash"]); code != http.StatusOK {
			t.Fatalf("%s: %d %s", test.verb, code, out)
		}
		if countRows(t, db, `SELECT COUNT(*) FROM placement_proposals WHERE id=$1 AND status=$2`, id, test.status) != 1 || waitingFor(t, h, r, cookie, owner.CSRF, id) != nil {
			t.Fatalf("%s left the placement waiting", test.verb)
		}
	}
}
