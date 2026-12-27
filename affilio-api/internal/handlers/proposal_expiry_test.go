package handlers

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func (f *permissionFixture) sweepExpired(at time.Time, want int) {
	f.t.Helper()
	stats, err := SweepORPOutcomes(context.Background(), f.db, f.hosted.BaseURL, at)
	if err != nil || stats.Expired != want {
		f.t.Fatalf("expired %d, want %d: %v", stats.Expired, want, err)
	}
}

func (f *permissionFixture) dealState(p party04, id string) any {
	f.t.Helper()
	_, body := postJSON(f.t, f.r, http.MethodGet, "/orp/deals/"+id, nil, bearerHeader(p.token))
	return docBody(f.t, body)["state"]
}

func TestUnansweredProposalExpires(t *testing.T) {
	f := setupPermissions(t)
	request := f.listed(f.payer, "Blog mention for a recipe app")
	answer := map[string]any{"terms": placementAnswer()}
	first := f.request(f.publisher, http.MethodPost, "/"+request+"/answers", answer, http.StatusOK)
	id := first["deal"].(string)
	agreed, _ := f.agreed(1500)
	now := time.Now()
	f.sweepExpired(now.Add(6*24*time.Hour), 0)
	f.sweepExpired(now.Add(8*24*time.Hour), 1)
	f.sweepExpired(now.Add(8*24*time.Hour), 0)
	if state := f.dealState(f.payer, id); state != "expired" {
		t.Fatalf("state %v", state)
	}
	if state := f.dealState(f.payer, agreed); state == "expired" {
		t.Fatal("an agreed deal expired")
	}
	if ended := f.lastEvent(f.payer, id); ended["state"] != "expired" || ended["by"] != nil {
		t.Fatalf("nobody ended it: %v", ended)
	}
	for _, p := range []party04{f.payer, f.publisher} {
		if !strings.Contains(f.inboxText(p), `"expired"`) {
			t.Fatal("a party was not told")
		}
	}
	if code, _ := f.send(f.payer, "0.3", "accept", id, map[string]any{"terms_hash": docBody(t, first)["terms_hash"]}); code != http.StatusConflict {
		t.Fatalf("an expired proposal was accepted: %d", code)
	}
	f.request(f.publisher, http.MethodPost, "/"+request+"/answers", answer, http.StatusOK)
}

func TestProposalKeepsTheDateItGives(t *testing.T) {
	f := setupPermissions(t)
	now := time.Now()
	offer := orpEnvelope("offer", "m_expiry_offer_1", f.payer.party, map[string]any{"terms": paidMention(1500), "expires": now.Add(20 * 24 * time.Hour).UTC().Format(time.RFC3339)})
	offer["to"] = f.publisher.party
	rec, body := postJSON(t, f.r, http.MethodPost, "/orp", offer, bearerHeader(f.payer.token))
	if rec.Code != http.StatusOK {
		t.Fatalf("propose %d %s", rec.Code, rec.Body)
	}
	id := body["deal"].(string)
	f.sweepExpired(now.Add(19*24*time.Hour), 0)
	rec, body = postJSON(t, f.r, http.MethodPost, "/orp/deals/"+id+"/counter", map[string]any{"base_terms_hash": docBody(t, body)["terms_hash"], "terms": paidMention(1600)}, bearerHeader(f.publisher.token))
	if rec.Code != http.StatusOK {
		t.Fatalf("counter %d %v", rec.Code, body)
	}
	f.sweepExpired(now.Add(8*24*time.Hour), 1)
}
