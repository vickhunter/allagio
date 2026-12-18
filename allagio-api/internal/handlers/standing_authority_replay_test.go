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
	rec, result = postJSON(t, f.orp, http.MethodPost, "/orp/deals/"+id+"/activate", nil, bearerHeader(f.publisher.token))
	if rec.Code != http.StatusOK || docBody(t, result)["state"] != "revoked" {
		t.Fatalf("explicit revoke confirmation: %d %s", rec.Code, rec.Body)
	}
}
