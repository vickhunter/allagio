package handlers

import (
	"net/http"
	"testing"
)

func TestStandingAuthorityReplayDoesNotApproveRevocation(t *testing.T) {
	f := setupStanding(t)
	f.create(t)
	id, hash := f.deal(t, "USD", "software.writing", false)
	if rec, _ := f.activate(t, id, hash, f.payer.token); rec.Code != http.StatusOK {
		t.Fatalf("initial standing activation: %d %s", rec.Code, rec.Body)
	}
	f.holdRevocation(t, id)
	rec, result := f.activate(t, id, hash, f.payer.token)
	if rec.Code != http.StatusOK || docBody(t, result)["state"] != "awaiting" {
		t.Fatalf("standing retry altered the held revocation: %d %s", rec.Code, rec.Body)
	}
	f.assertRevocationHeld(t, id)
	rec, _ = postJSON(t, f.orp, http.MethodPost, "/orp/deals/"+id+"/activate", nil, bearerHeader(f.publisher.token))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("agent confirmed its own revoke ask: %d %s", rec.Code, rec.Body)
	}
	f.assertRevocationHeld(t, id)
	if code, body := approveDealAt(t, f.db, f.orp, f.base, f.publisher.owner, id); code != http.StatusOK || dealState(t, f.db, id) != "revoked" {
		t.Fatalf("owner revoke confirmation: %d %v", code, body)
	}
}
