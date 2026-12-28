package handlers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"affilio-api/internal/database"
	"github.com/gin-gonic/gin"
)

type standingFixture struct {
	db                  *database.DB
	host                *ORPHost
	orp, ownerAPI       http.Handler
	payer, publisher    party04
	cookie, other       *http.Cookie
	csrf, otherCSRF     string
	base, grant, policy string
	n                   int
}

func setupStanding(t *testing.T) *standingFixture {
	t.Helper()
	db, host, r, cleanup := newORP04(t)
	t.Cleanup(cleanup)
	base := host.Entry.BaseURL
	payer, publisher := joinDefault(t, r), joinAuto(t, db, r)
	cookie, csrf := sessionForOwner(t, db, payer.owner, base)
	other, otherCSRF := sessionForOwner(t, db, publisher.owner, base)
	ctx := context.Background()
	if err := db.SaveStepModes(ctx, payer.owner, "", database.StepModes{Accept: database.ModeAuto, Payout: database.ModeAuto}); err != nil {
		t.Fatal(err)
	}
	var grant string
	if err := db.Pool.QueryRow(ctx, `SELECT id::text FROM agent_join_tokens WHERE owner_id=$1`, payer.owner).Scan(&grant); err != nil {
		t.Fatal(err)
	}
	ownerAPI := gin.New()
	(&HostedHandler{DB: db, BaseURL: base}).Mount(ownerAPI)
	return &standingFixture{db: db, host: host, orp: r, ownerAPI: ownerAPI, payer: payer, publisher: publisher, cookie: cookie, other: other,
		csrf: csrf, otherCSRF: otherCSRF, base: base, grant: grant}
}

const standingPath = "/owner/api/standing-authority"

func (f *standingFixture) ownerRequest(method, path, payload string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", f.base)
	req.Header.Set("X-CSRF-Token", csrf)
	if cookie != nil {
		req.AddCookie(cookie)
	} else {
		req.Header.Set("Authorization", "Bearer "+f.payer.token)
	}
	rec := httptest.NewRecorder()
	f.ownerAPI.ServeHTTP(rec, req)
	return rec
}

func (f *standingFixture) policyBody() string {
	return fmt.Sprintf(`{"agent_grant_id":%q,"steps":["activate"],"allowed_categories":["software.writing"],"currency":"USD","max_per_deal_minor":60,"period_cap_minor":100,"period":"day","expires_at":%q}`,
		f.grant, time.Now().UTC().Add(time.Minute).Format(time.RFC3339))
}

func (f *standingFixture) create(t *testing.T) {
	t.Helper()
	rec := f.ownerRequest(http.MethodPost, standingPath, f.policyBody(), f.cookie, f.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create policy: %d %s", rec.Code, rec.Body)
	}
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT id::text FROM standing_authority_policies WHERE revoked_at IS NULL`).Scan(&f.policy); err != nil {
		t.Fatal(err)
	}
}

func (f *standingFixture) deal(t *testing.T, currency, category string, uncapped bool) (string, string) {
	t.Helper()
	f.n++
	terms := testTerms()
	terms["categories"] = []any{category}
	place := terms["obligations"].([]any)[0].(map[string]any)
	place["by"] = "offerer"
	pay := map[string]any{"id": "fee", "action": "pay", "by": "acceptor", "per": "deal", "after": "place",
		"amount": map[string]any{"amount_minor": 60, "currency": currency}}
	if uncapped {
		pay["per"] = "click"
	}
	terms["obligations"] = []any{place, pay}
	env := orpEnvelope("offer", fmt.Sprintf("m_stand_offer%d", f.n), f.publisher.party, map[string]any{"terms": terms})
	env["to"] = f.payer.party
	rec, doc := postJSON(t, f.orp, http.MethodPost, "/orp", env, bearerHeader(f.publisher.token))
	if rec.Code != http.StatusOK {
		t.Fatalf("offer: %d %s", rec.Code, rec.Body)
	}
	id, _ := doc["deal"].(string)
	hash, _ := docBody(t, doc)["terms_hash"].(string)
	accept := orpEnvelope("accept", fmt.Sprintf("m_stand_accept%d", f.n), f.payer.party, map[string]any{"terms_hash": hash})
	accept["deal"] = id
	rec, doc = postJSON(t, f.orp, http.MethodPost, "/orp", accept, bearerHeader(f.payer.token))
	if rec.Code != http.StatusOK || docBody(t, doc)["state"] != "awaiting" {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body)
	}
	return id, hash
}

func (f *standingFixture) activate(t *testing.T, id, hash, bearer string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	return postJSON(t, f.orp, http.MethodPost, "/orp/deals/"+id+"/activate?terms_hash="+url.QueryEscape(hash), nil, bearerHeader(bearer))
}

func (f *standingFixture) holdRevocation(t *testing.T, id string) {
	t.Helper()
	setStepMode(t, f.db, f.publisher.owner, database.StepRevoke, database.ModeAsk)
	msg := orpEnvelope("revoke", "m_stand_revoke1", f.publisher.party, map[string]any{"scope": "deal", "reason": "owner_request"})
	msg["deal"] = id
	rec, snapshot := postJSON(t, f.orp, http.MethodPost, "/orp", msg, bearerHeader(f.publisher.token))
	if rec.Code != http.StatusOK || docBody(t, snapshot)["state"] != "awaiting" {
		t.Fatalf("hold revocation: %d %s", rec.Code, rec.Body)
	}
	f.assertRevocationHeld(t, id)
}

func (f *standingFixture) assertRevocationHeld(t *testing.T, id string) {
	t.Helper()
	deal, found, err := f.db.GetORPDeal(context.Background(), id)
	waiting, decodeErr := decodeObject(deal.Waiting)
	if err != nil || !found || deal.State != "awaiting" || decodeErr != nil || waiting["step"] != "revoke" || waiting["party"] != f.publisher.party {
		t.Fatalf("revocation not held: state=%s waiting=%s found=%v read=%v decode=%v", deal.State, deal.Waiting, found, err, decodeErr)
	}
}

func TestStandingAuthorityOwnerConfirmationPreservesNewRevocationHold(t *testing.T) {
	f := setupStanding(t)
	id, hash := f.deal(t, "USD", "software.writing", false)
	rec, body := f.activate(t, id, hash, f.payer.token)
	link, _ := body["owner_approval_url"].(string)
	if rec.Code != http.StatusForbidden || link == "" {
		t.Fatalf("expected owner confirmation: %d %s", rec.Code, rec.Body)
	}
	form := url.Values{"csrf": {f.csrf}, "terms_hash": {hash}}
	req := httptest.NewRequest(http.MethodPost, strings.TrimPrefix(link, f.base), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", f.base)
	req.AddCookie(f.cookie)

	entered, resume, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var paused atomic.Bool
	f.host.Now = func() time.Time {
		if paused.CompareAndSwap(false, true) {
			close(entered)
			<-resume
		}
		return time.Now()
	}
	confirmation := httptest.NewRecorder()
	go func() {
		f.orp.ServeHTTP(confirmation, req)
		close(done)
	}()
	resumed := false
	defer func() {
		if !resumed {
			close(resume)
		}
		<-done
	}()
	select {
	case <-entered:
	case <-done:
		t.Fatalf("owner confirmation failed before reading the deal: %d %s", confirmation.Code, confirmation.Body)
	}
	f.holdRevocation(t, id)
	close(resume)
	resumed = true
	<-done
	if confirmation.Code != http.StatusConflict {
		t.Fatalf("stale owner confirmation: got %d %s; want 409", confirmation.Code, confirmation.Body)
	}
	f.assertRevocationHeld(t, id)
}

func TestStandingAuthorityConcurrentCap(t *testing.T) {
	f := setupStanding(t)
	f.create(t)
	ids, hashes := make([]string, 2), make([]string, 2)
	for i := range ids {
		ids[i], hashes[i] = f.deal(t, "USD", "software.writing", false)
	}
	start := make(chan struct{})
	results := make(chan int, len(ids))
	for i := range ids {
		go func(i int) {
			<-start
			req := httptest.NewRequest(http.MethodPost, "/orp/deals/"+ids[i]+"/activate?terms_hash="+url.QueryEscape(hashes[i]), nil)
			req.Header.Set("Authorization", "Bearer "+f.payer.token)
			rec := httptest.NewRecorder()
			f.orp.ServeHTTP(rec, req)
			results <- rec.Code
		}(i)
	}
	close(start)
	codes := map[int]int{}
	for range ids {
		codes[<-results]++
	}
	if codes[http.StatusOK] != 1 || codes[http.StatusForbidden] != 1 {
		t.Fatalf("concurrent activation statuses: %v", codes)
	}
	ctx := context.Background()
	var id, hash string
	var amount int
	if err := f.db.Pool.QueryRow(ctx, `SELECT deal_id, terms_hash, amount_minor FROM standing_authority_reservations`).Scan(&id, &hash, &amount); err != nil || amount != 60 {
		t.Fatalf("reservation: amount=%d err=%v", amount, err)
	}
	rec, snapshot := postJSON(t, f.orp, http.MethodGet, "/orp/deals/"+id, nil, bearerHeader(f.publisher.token))
	ext, _ := snapshot["ext"].(map[string]any)
	status, _ := ext[standingAuthorityExt].(map[string]any)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || docBody(t, snapshot)["state"] != "active" ||
		len(status) != 5 || status["authority_id"] != f.policy+":1" || status["terms_hash"] != hash || status["step"] != "activate" ||
		status["status"] != "committed" || status["valid_until"] == nil {
		t.Fatalf("participant status: %d %s", rec.Code, rec.Body)
	}
	stranger := joinDefault(t, f.orp)
	if rec, _ = postJSON(t, f.orp, http.MethodGet, "/orp/deals/"+id, nil, bearerHeader(stranger.token)); rec.Code != http.StatusNotFound {
		t.Fatalf("outsider status: %d %s", rec.Code, rec.Body)
	}
	if rec = f.ownerRequest(http.MethodPost, standingPath+"/"+f.policy+"/revoke", "", f.cookie, f.csrf); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
	}
	if rec, _ = f.activate(t, id, hash, f.payer.token); rec.Code != http.StatusOK {
		t.Fatalf("idempotent retry after revoke: %d %s", rec.Code, rec.Body)
	}
	var reservations int
	if err := f.db.Pool.QueryRow(ctx, `SELECT count(*) FROM standing_authority_reservations`).Scan(&reservations); err != nil || reservations != 1 {
		t.Fatalf("reservations=%d err=%v", reservations, err)
	}
	t.Logf("two simultaneous 60 USD-minor commitments against cap 100: %v; one reservation and participant-only receipt", codes)
}

func TestStandingAuthorityRevocationWinsLockedRace(t *testing.T) {
	f := setupStanding(t)
	f.create(t)
	id, hash := f.deal(t, "USD", "software.writing", false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := f.db.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	var pid int
	if err = tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `UPDATE standing_authority_policies SET revoked_at=clock_timestamp() WHERE id=$1`, f.policy); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/orp/deals/"+id+"/activate?terms_hash="+url.QueryEscape(hash), nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+f.payer.token)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		f.orp.ServeHTTP(rec, req)
		close(done)
	}()
	for {
		var blocked bool
		err = f.db.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))`, pid).Scan(&blocked)
		if err != nil {
			t.Fatalf("activation never waited for revocation lock: %v", err)
		}
		if blocked {
			break
		}
		select {
		case <-done:
			t.Fatalf("activation completed before revocation committed: %d %s", rec.Code, rec.Body)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	<-done
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "owner_approval_url") {
		t.Fatalf("lost revoke race: %d %s", rec.Code, rec.Body)
	}
	var state string
	var count int
	if err = f.db.Pool.QueryRow(ctx, `SELECT state, (SELECT count(*) FROM standing_authority_reservations) FROM orp_deals WHERE id=$1`, id).Scan(&state, &count); err != nil || state != "awaiting" || count != 0 {
		t.Fatalf("state=%s reservations=%d err=%v", state, count, err)
	}
	t.Log("activation blocked on the policy lock; revocation committed first; no reservation or state change")
}

func TestStandingAuthorityOwnerScopeAndFallback(t *testing.T) {
	f := setupStanding(t)
	id, hash := f.deal(t, "USD", "software.writing", false)
	if rec, body := f.activate(t, id, hash, f.payer.token); rec.Code != http.StatusForbidden || body["reason"] != "owner_approval" {
		t.Fatalf("missing policy: %d %s", rec.Code, rec.Body)
	}
	payload := f.policyBody()
	for _, tc := range []struct {
		name   string
		cookie *http.Cookie
		csrf   string
		want   int
	}{
		{"agent only", nil, "", http.StatusUnauthorized},
		{"missing CSRF", f.cookie, "", http.StatusForbidden},
		{"wrong owner", f.other, f.otherCSRF, http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if rec := f.ownerRequest(http.MethodPost, standingPath, payload, tc.cookie, tc.csrf); rec.Code != tc.want {
				t.Fatalf("create: %d %s", rec.Code, rec.Body)
			}
		})
	}
	f.create(t)
	if rec := f.ownerRequest(http.MethodGet, standingPath, "", f.cookie, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), f.policy) {
		t.Fatalf("owner list: %d %s", rec.Code, rec.Body)
	}
	if rec := f.ownerRequest(http.MethodGet, standingPath, "", f.other, ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), f.policy) {
		t.Fatalf("wrong-owner list: %d %s", rec.Code, rec.Body)
	}
	if rec := f.ownerRequest(http.MethodPost, standingPath+"/"+f.policy+"/revoke", "", f.other, f.otherCSRF); rec.Code != http.StatusNotFound {
		t.Fatalf("wrong-owner revoke: %d %s", rec.Code, rec.Body)
	}
	fallback := func(t *testing.T, id, hash, token string) string {
		t.Helper()
		rec, body := f.activate(t, id, hash, token)
		link, _ := body["owner_approval_url"].(string)
		if rec.Code != http.StatusForbidden || body["reason"] != "owner_approval" || !strings.HasPrefix(link, f.base+"/orp/approve/") {
			t.Fatalf("fallback: %d %s", rec.Code, rec.Body)
		}
		return strings.TrimPrefix(link, f.base)
	}
	t.Run("changed hash", func(t *testing.T) { fallback(t, id, "sha256-stale", f.payer.token) })
	t.Run("wrong grant owner", func(t *testing.T) {
		rec, body := f.activate(t, id, hash, f.publisher.token)
		if rec.Code != http.StatusForbidden || body["reason"] != "owner_approval" || body["owner_approval_url"] != nil {
			t.Fatalf("other party's hold: %d %s", rec.Code, rec.Body)
		}
	})
	for _, tc := range []struct {
		name, currency, category string
		uncapped                 bool
	}{
		{"currency mismatch", "EUR", "software.writing", false},
		{"category mismatch", "USD", "software.other", false},
		{"uncapped", "USD", "software.writing", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, hash := f.deal(t, tc.currency, tc.category, tc.uncapped)
			fallback(t, id, hash, f.payer.token)
		})
	}
	ctx := context.Background()
	if err := f.db.SaveStepModes(ctx, f.payer.owner, "", database.StepModes{Accept: database.ModeAuto, Payout: database.ModeAsk}); err != nil {
		t.Fatal(err)
	}
	t.Run("payout hold", func(t *testing.T) { fallback(t, id, hash, f.payer.token) })
	if err := f.db.SaveStepModes(ctx, f.payer.owner, "", database.StepModes{Accept: database.ModeAsk, Payout: database.ModeAuto}); err != nil {
		t.Fatal(err)
	}
	t.Run("accept on ask", func(t *testing.T) { fallback(t, id, hash, f.payer.token) })
	if err := f.db.SaveStepModes(ctx, f.payer.owner, "", database.StepModes{Accept: database.ModeAuto, Payout: database.ModeAuto}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Pool.Exec(ctx, `UPDATE standing_authority_policies SET expires_at=clock_timestamp()-interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	var link string
	t.Run("expired policy", func(t *testing.T) { link = fallback(t, id, hash, f.payer.token) })
	var count int
	if err := f.db.Pool.QueryRow(ctx, `SELECT count(*) FROM standing_authority_reservations`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("fallback reservations=%d err=%v", count, err)
	}
	manual := func(method, hash string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		form := url.Values{"csrf": {csrf}, "terms_hash": {hash}}
		req := httptest.NewRequest(method, link, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", f.base)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		f.orp.ServeHTTP(rec, req)
		return rec
	}
	if rec := manual(http.MethodGet, "", f.cookie, f.csrf); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), hash) {
		t.Fatalf("human form: %d %s", rec.Code, rec.Body)
	}
	if rec := manual(http.MethodPost, hash, f.other, f.otherCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong human owner: %d %s", rec.Code, rec.Body)
	}
	if rec := manual(http.MethodPost, "sha256-stale", f.cookie, f.csrf); rec.Code != http.StatusConflict {
		t.Fatalf("stale human confirmation: %d %s", rec.Code, rec.Body)
	}
	if rec := manual(http.MethodPost, hash, f.cookie, f.csrf); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state":"active"`) {
		t.Fatalf("human approval: %d %s", rec.Code, rec.Body)
	}
	t.Run("expired grant", func(t *testing.T) {
		if _, err := f.db.Pool.Exec(ctx, `UPDATE agent_join_tokens SET expires_at=clock_timestamp()-interval '1 hour' WHERE id=$1`, f.grant); err != nil {
			t.Fatal(err)
		}
		if rec, _ := f.activate(t, id, hash, f.payer.token); rec.Code != http.StatusUnauthorized {
			t.Fatalf("expired grant: %d %s", rec.Code, rec.Body)
		}
	})
}
