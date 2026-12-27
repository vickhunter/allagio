package handlers

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/services"
)

func (f *permissionFixture) connectApp(p party04, scope string) party04 {
	f.t.Helper()
	cookie := f.cookies[p.owner]
	owner, err := f.db.OwnerSession(context.Background(), services.HashAPIKey(cookie.Value))
	if err != nil {
		f.t.Fatal(err)
	}
	values, _ := authorizeTestAgent(f.t, f.hosted, f.owners, owner, cookie, scope)
	rec, body := exchangeTestToken(f.t, f.hosted, f.owners, values)
	token, _ := body["access_token"].(string)
	if rec.Code != http.StatusOK || token == "" {
		f.t.Fatalf("connect: %d %v", rec.Code, body)
	}
	return party04{token: token, party: p.party, owner: p.owner}
}

func (f *permissionFixture) grantID(app party04) string {
	f.t.Helper()
	g, err := f.db.DealBearer(context.Background(), services.HashAPIKey(app.token), f.hosted.resource())
	if err != nil {
		f.t.Fatal(err)
	}
	return g.ID
}

func TestConnectedAppDealsWaitForItsOwner(t *testing.T) {
	f := setupPermissions(t)
	joined := f.payer
	f.payer = f.connectApp(joined, "maker deals")

	rec, body := postJSON(t, f.r, http.MethodPost, "/orp/join", map[string]any{}, bearerHeader(f.payer.token))
	if rec.Code != http.StatusOK || body["party"] != joined.party {
		t.Fatalf("the app acts for another party: %d %v", rec.Code, body)
	}

	id, _ := f.agreed(1500)
	if code := f.activate(f.payer, id); code != http.StatusForbidden {
		t.Fatalf("the app started a paid deal: %d", code)
	}
	item := f.onlyApproval(f.payer)
	if code, body := f.owner(f.payer, http.MethodPost, "/approvals/"+item["id"].(string)+"/approve", map[string]any{"terms_hash": item["terms_hash"]}); code != http.StatusOK || dealState(t, f.db, id) != "active" {
		t.Fatalf("approve: %d %v", code, body)
	}

	f.permit(f.payer, map[string]any{"steps": map[string]any{"accept": "auto"}, "max_per_deal": usd(2000), "max_per_month": usd(90000)})
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"accept": "auto"}})
	id, _ = f.agreed(1500)
	if code := f.activate(f.payer, id); code != http.StatusOK || dealState(t, f.db, id) != "active" {
		t.Fatalf("the app could not start a deal inside the limits: %d", code)
	}

	if code, body := f.owner(f.payer, http.MethodPost, "/agents/"+f.grantID(f.payer)+"/disconnect", nil); code != http.StatusOK {
		t.Fatalf("disconnect: %d %v", code, body)
	}
	if code, _ := f.propose(paidMention(1500)); code != http.StatusUnauthorized {
		t.Fatalf("a disconnected app made an offer: %d", code)
	}
}

func TestConnectedAppFollowsItsOwnPermissions(t *testing.T) {
	f := setupPermissions(t)
	joined := f.payer
	f.payer = f.connectApp(joined, "maker deals")
	if code, body := f.owner(joined, http.MethodPut, "/agents/"+f.grantID(f.payer)+"/permissions", map[string]any{"steps": map[string]any{"propose": "off"}}); code != http.StatusOK {
		t.Fatalf("agent permissions: %d %v", code, body)
	}
	if code, body := f.propose(paidMention(1500)); code != http.StatusForbidden {
		t.Fatalf("the app may not propose, got %d %v", code, body)
	}
	f.payer = joined
	if code, body := f.propose(paidMention(1500)); code != http.StatusOK {
		t.Fatalf("the owner's other agent: %d %v", code, body)
	}
}

func TestConnectedAppWithoutDealsScope(t *testing.T) {
	f := setupPermissions(t)
	app := f.connectApp(f.payer, "maker")
	offer := orpEnvelope("offer", "m_scope_offer", app.party, map[string]any{"terms": paidMention(1500)})
	offer["to"] = f.publisher.party
	for _, tc := range []struct {
		method, path string
		payload      any
	}{
		{http.MethodPost, "/orp", offer},
		{http.MethodPost, "/orp/join", map[string]any{}},
		{http.MethodPost, "/v1/party-claims", map[string]any{}},
		{http.MethodGet, "/v1/step-modes", nil},
	} {
		rec, _ := postJSON(t, f.r, tc.method, tc.path, tc.payload, bearerHeader(app.token))
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "allow deals") {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}

func TestConnectedAppCannotTakeOverTheAccount(t *testing.T) {
	f := setupPermissions(t)
	app := f.connectApp(f.payer, "maker deals")
	if rec, _ := postJSON(t, f.r, http.MethodPost, "/v1/party-claims", map[string]any{}, bearerHeader(app.token)); rec.Code != http.StatusForbidden {
		t.Errorf("the app made a claim link: %d %s", rec.Code, rec.Body)
	}
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	key := map[string]any{"kty": "OKP", "crv": "Ed25519", "kid": "app1", "x": base64.RawURLEncoding.EncodeToString(pub)}
	if rec, body := postJSON(t, f.r, http.MethodPost, "/orp/join", map[string]any{"key": key}, bearerHeader(app.token)); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "join_key_scope") {
		t.Errorf("the app added a signing key: %d %v", rec.Code, body)
	}
}

func TestStandingAuthorityCoversConnectedApps(t *testing.T) {
	f := setupPermissions(t)
	ctx := context.Background()
	policy := func(grant string) *database.StandingPolicy {
		return &database.StandingPolicy{AgentGrantID: grant, Steps: []string{"activate"}, Categories: []string{"software.writing"}, Currency: "USD",
			PerDealMinor: 60, PeriodCapMinor: 100, Period: "day", ExpiresAt: time.Now().Add(time.Hour)}
	}
	if err := f.db.CreateStandingPolicy(ctx, f.payer.owner, policy(f.grantID(f.connectApp(f.payer, "maker deals")))); err != nil {
		t.Fatalf("policy for a connected app: %v", err)
	}
	app := f.connectApp(f.payer, "maker")
	g, err := f.db.AgentToken(ctx, services.HashAPIKey(app.token), f.hosted.resource())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.CreateStandingPolicy(ctx, f.payer.owner, policy(g.ID)); err == nil {
		t.Fatal("a policy covers an app that may not make deals")
	}
}

func TestConsentNamesDeals(t *testing.T) {
	f := setupPermissions(t)
	f.connectApp(f.payer, "maker")
	ask := func(scope string) string {
		t.Helper()
		client := "consent-" + strings.ReplaceAll(scope, " ", "-")
		redirect := "http://127.0.0.1:32001/callback"
		if err := f.db.SaveOAuthClient(context.Background(), database.OAuthClient{ID: client, Name: "Client", RedirectURIs: []string{redirect}}); err != nil {
			t.Fatal(err)
		}
		q := url.Values{"client_id": {client}, "redirect_uri": {redirect}, "resource": {f.hosted.resource()}, "response_type": {"code"},
			"code_challenge": {strings.Repeat("a", 43)}, "code_challenge_method": {"S256"}}
		if scope != "" {
			q.Set("scope", scope)
		}
		req := httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+q.Encode(), nil)
		req.AddCookie(f.cookies[f.payer.owner])
		rec := httptest.NewRecorder()
		f.owners.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("authorize %q: %d %s", scope, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	for scope, deals := range map[string]bool{"": true, "maker deals": true, "maker": false} {
		if got := strings.Contains(ask(scope), "make deals for you"); got != deals {
			t.Errorf("scope %q names deals: %v", scope, got)
		}
	}
}

func TestConnectedAppFollowsTheOwnersAccount(t *testing.T) {
	f := setupPermissions(t)
	ctx := context.Background()
	app := f.connectApp(f.payer, "maker deals")
	owner, err := f.db.OwnerSession(ctx, services.HashAPIKey(f.cookies[app.owner].Value))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.CreateOwnerAccount(ctx, owner, "publisher", "https://notes.test", "hash", "prefix"); err != nil {
		t.Fatal(err)
	}
	g, err := f.db.DealBearer(ctx, services.HashAPIKey(app.token), f.hosted.resource())
	if err != nil || g.SiteID == "" {
		t.Fatalf("the site's choices do not reach the app: %+v %v", g, err)
	}
	dealsOnly := f.connectApp(f.payer, "deals")
	if _, err := f.db.Pool.Exec(ctx, `UPDATE makers SET status='suspended' WHERE id=(SELECT maker_id FROM owners WHERE id=$1)`, app.owner); err != nil {
		t.Fatal(err)
	}
	f.payer = dealsOnly
	if code, _ := f.propose(paidMention(1500)); code != http.StatusUnauthorized {
		t.Fatalf("an app of a suspended account made an offer: %d", code)
	}
}

func TestReconnectedAppKeepsItsPermissions(t *testing.T) {
	f := setupPermissions(t)
	ctx := context.Background()
	const client = "same-client"
	if err := f.db.SaveOAuthClient(ctx, database.OAuthClient{ID: client, Name: "Client", RedirectURIs: []string{"http://127.0.0.1:1/cb"}}); err != nil {
		t.Fatal(err)
	}
	connect := func(id string) string {
		t.Helper()
		if err := f.db.SaveOAuthRequest(ctx, database.OAuthRequest{ID: id, OwnerID: f.payer.owner, ClientID: client, Resource: f.hosted.resource(), Scope: "deals"}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.AuthorizeAgent(ctx, id, f.payer.owner, "code-"+id); err != nil {
			t.Fatal(err)
		}
		var grant string
		if err := f.db.Pool.QueryRow(ctx, `SELECT grant_id::text FROM oauth_codes WHERE code_hash=$1`, "code-"+id).Scan(&grant); err != nil {
			t.Fatal(err)
		}
		return grant
	}
	first := connect("first")
	if code, body := f.owner(f.payer, http.MethodPut, "/agents/"+first+"/permissions", map[string]any{"steps": map[string]any{"propose": "off"}, "max_per_deal": usd(2000)}); code != http.StatusOK {
		t.Fatalf("permissions: %d %v", code, body)
	}
	own, err := f.db.AgentPermissions(ctx, f.payer.owner, connect("second"))
	if err != nil || own.Steps["propose"] != "off" || own.Limits.MaxPerDealMinor == nil || *own.Limits.MaxPerDealMinor != 2000 {
		t.Fatalf("after connecting again: %+v %v", own, err)
	}
}
