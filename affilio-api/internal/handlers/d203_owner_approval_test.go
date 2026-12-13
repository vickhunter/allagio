package handlers

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"affilio-api/internal/database"
)

func TestD203ListingApproval(t *testing.T) {
	db, host, r, cleanup := newORP04(t)
	defer cleanup()
	e := &orp04Env{t: t, r: r}
	maker, other := joinDefault(t, r), joinDefault(t, r)
	for _, version := range []string{"0.3", "0.4"} {
		code, reply := e.send(maker, version, "offer", "", map[string]any{"terms": testTerms()})
		if code != http.StatusOK {
			t.Fatalf("offer: %d %v", code, reply)
		}
		body := docBody(t, reply)
		esc := d203Waiting(t, reply, host.Entry.BaseURL)
		path := "/orp/approve/" + esc
		refused, _ := postJSON(t, r, http.MethodPost, path, nil, bearerHeader(other.token))
		if refused.Code != http.StatusForbidden {
			t.Errorf("wrong agent: %d %s", refused.Code, refused.Body)
		}
		approved, out := postJSON(t, r, http.MethodPost, path, nil, bearerHeader(maker.token))
		if approved.Code != http.StatusOK || docBody(t, out)["waiting"] != nil {
			t.Fatalf("approve: %d %s", approved.Code, approved.Body)
		}
		if _, listed, err := db.GetORPOffer(context.Background(), body["id"].(string)); err != nil || !listed {
			t.Fatalf("listed=%v err=%v", listed, err)
		}
	}
}

func d203Waiting(t *testing.T, msg map[string]any, origin string) string {
	t.Helper()
	body := docBody(t, msg)
	waiting, _ := body["waiting"].(map[string]any)
	esc, _ := waiting["escalation"].(string)
	extensions, _ := msg["ext"].(map[string]any)
	approval, _ := extensions["dev.allagio.owner-approval"].(map[string]any)
	if esc == "" || approval["owner_approval_url"] != origin+"/owner/approve/"+esc || waiting["url"] != origin+"/orp/approve/"+esc {
		t.Errorf("wrong waiting link: %v, %v", waiting, approval)
	}
	return esc
}

func TestD203OwnerApprovalJSONAndNextPoll(t *testing.T) {
	db, host, r, cleanup := newORP04(t)
	defer cleanup()
	base := host.Entry.BaseURL
	e := &orp04Env{t: t, r: r}
	maker := joinAuto(t, db, r)
	pub := joinDefault(t, r)
	if err := db.SaveHumanApprovalSteps(context.Background(), pub.owner, []string{"ask"}); err != nil {
		t.Fatal(err)
	}
	cookie, csrf := sessionForOwner(t, db, pub.owner, base)
	wrongCookie, _ := sessionForOwner(t, db, maker.owner, base)
	const publicName, privateEmail = "Example maker", "private@example.test"
	if _, err := db.Pool.Exec(context.Background(), "UPDATE owners SET name=$2, email=$3 WHERE id=$1", maker.owner, publicName, privateEmail); err != nil {
		t.Fatal(err)
	}
	(&HostedHandler{DB: db, BaseURL: base}).Mount(r.(*gin.Engine))
	for _, action := range []string{"approve", "deny"} {
		status, offer := e.send(maker, "0.4", "offer", "", map[string]any{
			"terms": shareTerms04(), "parties": percentParties([]party04{maker, pub}),
		})
		if status != http.StatusOK {
			t.Fatalf("offer: %d %v", status, offer)
		}
		id := offer["deal"].(string)
		code, reply := e.send(pub, "0.4", "accept", id, map[string]any{"terms_hash": docBody(t, offer)["terms_hash"]})
		if code != http.StatusOK {
			t.Fatalf("accept: %d %v", code, reply)
		}
		path := "/owner/approve/" + d203Waiting(t, reply, base)
		headers := map[string]string{"Accept": "application/json"}
		anon, anonBody := serveCookie(t, r, http.MethodGet, path, nil, headers)
		if anon.Code != 401 || anonBody["sign_in"] == nil || strings.Contains(anon.Body.String(), id) {
			t.Errorf("signed out %d %s", anon.Code, anon.Body)
		}
		wrong, wrongBody := serveCookie(t, r, http.MethodGet, path, wrongCookie, headers)
		if wrong.Code != 403 || wrongBody["terms"] != nil || wrongBody["csrf"] != nil {
			t.Errorf("wrong owner %d %s", wrong.Code, wrong.Body)
		}
		unknown, _ := serveCookie(t, r, http.MethodGet, "/owner/approve/esc_unknown", cookie, headers)
		if unknown.Code != 404 {
			t.Errorf("unknown: %d %s", unknown.Code, unknown.Body)
		}
		browser, _ := serveCookie(t, r, http.MethodGet, path, cookie, nil)
		if browser.Code != 200 || !strings.Contains(browser.Body.String(), "data-approval") ||
			strings.Contains(browser.Body.String(), csrf) || strings.Contains(browser.Body.String(), privateEmail) {
			t.Errorf("browser page: %d %s", browser.Code, browser.Body)
		}
		ok, data := serveCookie(t, r, http.MethodGet, path, cookie, headers)
		if ok.Code != 200 || data["csrf"] != csrf || data["approve_url"] != path+"/approve" || data["deny_url"] != path+"/deny" ||
			data["escalation"] == nil || data["action"] == nil || data["parties"] == nil || data["terms"] == nil || data["deal"] == nil {
			t.Errorf("approval data: %d %s", ok.Code, ok.Body)
		}
		if !strings.Contains(ok.Body.String(), publicName) || strings.Contains(ok.Body.String(), privateEmail) {
			t.Errorf("public names / private emails: %s", ok.Body)
		}
		dash, _ := serveCookie(t, r, http.MethodGet, "/owner/api/deals/"+id, cookie, headers)
		if dash.Code != 200 || !strings.Contains(dash.Body.String(), base+path) {
			t.Errorf("owner deals API: %d %s", dash.Code, dash.Body)
		}
		_, inbox := postJSON(t, r, http.MethodGet, "/orp/inbox", nil, bearerHeader(pub.token))
		if !strings.Contains(mustJSON(inbox), base+path) {
			t.Errorf("pending link missing from inbox: %v", inbox)
		}
		cursor := inbox["next"].(string)
		postHeaders := map[string]string{"Content-Type": "application/json", "Origin": base}
		noCSRF, _ := serveCookie(t, r, http.MethodPost, path+"/"+action, cookie, postHeaders)
		if noCSRF.Code != 403 {
			t.Errorf("no CSRF: %d %s", noCSRF.Code, noCSRF.Body)
		}
		postHeaders["X-CSRF-Token"] = csrf
		done, _ := serveCookie(t, r, http.MethodPost, path+"/"+action, cookie, postHeaders)
		if done.Code != 200 {
			t.Errorf("%s: %d %s", action, done.Code, done.Body)
		}
		poll, snapshot := postJSON(t, r, http.MethodGet, "/orp/deals/"+id, nil, bearerHeader(pub.token))
		want := "active"
		if action == "deny" {
			want = "declined"
		}
		if poll.Code != 200 || docBody(t, snapshot)["state"] != want || docBody(t, snapshot)["waiting"] != nil {
			t.Errorf("first poll: %d %s", poll.Code, poll.Body)
		}
		_, next := postJSON(t, r, http.MethodGet, "/orp/inbox?after="+cursor, nil, bearerHeader(pub.token))
		events := mustJSON(next)
		if !strings.Contains(events, `"state":"`+want+`"`) || strings.Contains(events, path) {
			t.Errorf("first inbox read: %s", events)
		}
		stale, _ := serveCookie(t, r, http.MethodGet, path, cookie, headers)
		if stale.Code != 404 && stale.Code != 409 {
			t.Errorf("resolved: %d %s", stale.Code, stale.Body)
		}
		if action == "approve" && !strings.Contains(partiesText(t, db, id), `"approved_by":"owner"`) {
			t.Errorf("expected one owner approval record")
		}
		if action == "approve" {
			code, revoke := e.send(pub, "0.4", "revoke", id, map[string]any{"scope": "deal"})
			if code != 200 || docBody(t, revoke)["state"] != "awaiting" {
				t.Fatalf("revoke: %d %v", code, revoke)
			}
			revokePath := "/owner/approve/" + d203Waiting(t, revoke, base)
			done, _ := serveCookie(t, r, http.MethodPost, revokePath+"/approve", cookie, postHeaders)
			_, poll := postJSON(t, r, http.MethodGet, "/orp/deals/"+id, nil, bearerHeader(pub.token))
			if done.Code != 200 || docBody(t, poll)["state"] != "revoked" || docBody(t, poll)["waiting"] != nil {
				t.Errorf("revoke approval: %d %s, poll %v", done.Code, done.Body, poll)
			}
		}
	}
}

func TestD203OwnerListingDenial(t *testing.T) {
	db, host, r, cleanup := newORP04(t)
	defer cleanup()
	maker := joinDefault(t, r)
	base := host.Entry.BaseURL
	cookie, csrf := sessionForOwner(t, db, maker.owner, base)
	e := &orp04Env{t: t, r: r}
	_, reply := e.send(maker, "0.4", "offer", "", map[string]any{"terms": shareTerms04()})
	body := docBody(t, reply)
	esc := d203Waiting(t, reply, base)
	path := "/owner/approve/" + esc
	headers := map[string]string{"Accept": "application/json", "Content-Type": "application/json", "Origin": base, "X-CSRF-Token": csrf}
	get, data := serveCookie(t, r, http.MethodGet, path, cookie, headers)
	if get.Code != 200 || data["terms"] == nil || data["deal"] != nil {
		t.Errorf("listing data: %d %s", get.Code, get.Body)
	}
	deny, _ := serveCookie(t, r, http.MethodPost, path+"/deny", cookie, headers)
	if deny.Code != 200 {
		t.Errorf("deny listing: %d %s", deny.Code, deny.Body)
	}
	offers, err := db.ListORPOffersForDiscovery(context.Background(), 100, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, offer := range offers {
		if offer.ID == body["id"] {
			t.Errorf("denied listing still discoverable")
		}
	}
}

func TestD203DisputeTimeoutAndRevoke(t *testing.T) {
	db, host, r, cleanup := newORP04(t)
	defer cleanup()
	now := host.now().UTC().Truncate(time.Second)
	host.Now = func() time.Time { return now }
	e := &orp04Env{t: t, r: r, now: host.Now}
	maker := joinAuto(t, db, r)
	pub := joinDefault(t, r)
	if err := db.SaveStepModes(context.Background(), maker.owner, "", database.StepModes{PlacementPublish: database.ModeAuto, Revoke: database.ModeAuto}); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"withdraw", "timeout"} {
		id, hash := directedDealID(t, r.(*gin.Engine), maker.token, maker.party, pub.party, suffix)
		activateDealID(t, r.(*gin.Engine), pub.token, pub.party, id, hash, suffix+"acc")
		var payoutID string
		if suffix == "withdraw" {
			payout := database.ORPPayout{
				ID: "po_d203_example", DealID: id, Obligation: "test-payment", PayerOwner: maker.owner, PayerParty: maker.party,
				PayeeOwner: pub.owner, PayeeParty: pub.party, AmountMinor: 100, Currency: "USD", Rail: "manual", Basis: "receipt", State: "payable",
			}
			if _, created, err := db.MintORPPayout(context.Background(), payout); !created || err != nil {
				t.Fatalf("mint payout: %v", err)
			}
			payoutID = payout.ID
		}
		openDispute(t, r.(*gin.Engine), maker.token, maker.party, id, "m_d203_open_"+suffix)
		code, _ := e.send(maker, "0.3", "revoke", id, map[string]any{"scope": "deal"})
		if code != 409 {
			t.Errorf("revoke while disputed: %d", code)
		}
		if suffix == "withdraw" {
			if _, sent, err := db.SettleORPPayout(context.Background(), payoutID, now); sent || err != nil {
				t.Errorf("settle while disputed: sent=%v err=%v", sent, err)
			}
			code, _ := withdrawDispute(r, maker.token, maker.party, id, "m_d203_withdraw")
			if code != 200 {
				t.Errorf("withdraw: %d", code)
			}
			if _, sent, err := db.SettleORPPayout(context.Background(), payoutID, now); !sent || err != nil {
				t.Errorf("settle after withdrawal: sent=%v err=%v", sent, err)
			}
		} else {
			_, before := postJSON(t, r, http.MethodGet, "/orp/inbox", nil, bearerHeader(pub.token))
			now = now.Add(14 * 24 * time.Hour)
			_, after := postJSON(t, r, http.MethodGet, "/orp/inbox?after="+before["next"].(string), nil, bearerHeader(pub.token))
			if !strings.Contains(mustJSON(after), "Dispute timed out after 14 days") {
				t.Errorf("timeout inbox event: %v", after)
			}
			poll, body := postJSON(t, r, http.MethodGet, "/orp/deals/"+id, nil, bearerHeader(pub.token))
			if poll.Code != 200 || docBody(t, body)["state"] != "active" {
				t.Errorf("after timeout: %d %s", poll.Code, poll.Body)
			}
			if code, body := e.send(maker, "0.3", "dispute", id, map[string]any{"action": "open", "obligation": "place", "claim": "not_done", "statement": "A second dispute"}); code != 200 {
				t.Fatalf("reopen: %d %v", code, body)
			}
			if code, body := e.send(maker, "0.3", "dispute", id, map[string]any{"action": "withdraw", "dispute": "d1"}); code != 200 {
				t.Fatalf("withdraw the second dispute: %d %v", code, body)
			}
		}
		code, body := e.send(maker, "0.3", "revoke", id, map[string]any{"scope": "deal"})
		if code != 200 || docBody(t, body)["state"] != "revoked" {
			t.Errorf("revoke after %s: %d %v", suffix, code, body)
		}
	}
}
