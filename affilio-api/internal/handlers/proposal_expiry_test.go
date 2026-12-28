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

func TestProposalDeadlineAppliesBeforeTheDailyPass(t *testing.T) {
	f := setupPermissions(t)
	for _, answer := range []string{"accept", "owner", "counter", "held counter", "slow accept"} {
		t.Run(answer, func(t *testing.T) {
			code, body := f.propose(paidMention(1500))
			if code != http.StatusOK {
				t.Fatalf("proposal: %d %v", code, body)
			}
			id := body["deal"].(string)
			hash := docBody(t, body)["terms_hash"]
			expire := func(ctx context.Context) error {
				_, err := f.db.Pool.Exec(ctx, `UPDATE orp_deals SET expires_at=clock_timestamp() WHERE id=$1`, id)
				return err
			}
			switch answer {
			case "slow accept":
				f.db.ORPBeforeEffect = expire
				defer func() { f.db.ORPBeforeEffect = nil }()
			case "counter":
				if _, err := f.db.Pool.Exec(context.Background(), `UPDATE orp_deals SET updated_at=now()-interval '7 days' WHERE id=$1`, id); err != nil {
					t.Fatal(err)
				}
			default:
				if err := expire(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			switch answer {
			case "owner":
				code, body = f.owner(f.publisher, http.MethodPost, "/deals/"+id+"/accept", map[string]any{"terms_hash": hash})
			case "counter", "held counter":
				if answer == "held counter" {
					setSteps(t, f.db, f.publisher.owner, map[string]string{"counter": "ask"})
				}
				code, body = f.send(f.publisher, "0.3", "counter", id, map[string]any{"terms": paidMention(1800)})
			default:
				code, body = f.send(f.publisher, "0.3", "accept", id, map[string]any{"terms_hash": hash})
			}
			if code != http.StatusConflict || (answer != "owner" && orpCode(body) != "state_conflict") {
				t.Errorf("%s returned %d, want conflict", answer, code)
			}
			deal, found, err := f.db.GetORPDeal(context.Background(), id)
			if err != nil || !found || deal.State != "proposed" || deal.TermsHash != hash {
				t.Errorf("original proposal changed: %s %v", deal.State, err)
			}
		})
	}
}

func TestAwaitingDealCanStartAfterTheProposalDate(t *testing.T) {
	f := setupPermissions(t)
	id, deal := f.agreed(1500)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"accept": "auto"}, "max_per_deal": usd(2000)})
	automatic, _ := f.agreed(1500)
	if _, err := f.db.Pool.Exec(context.Background(), `UPDATE orp_deals SET expires_at=now()-interval '1 day' WHERE id IN ($1,$2)`, id, automatic); err != nil {
		t.Fatal(err)
	}
	if code := f.activate(f.publisher, automatic); code != http.StatusOK {
		t.Fatalf("activation: %d", code)
	}
	f.do(f.payer, http.MethodPost, "/deals/"+id+"/accept", map[string]any{"terms_hash": deal["terms_hash"]}, http.StatusOK)
	if dealState(t, f.db, id) != "active" {
		t.Fatal("owner's yes did not start the deal")
	}
}
