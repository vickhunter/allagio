package handlers

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/middleware"
	"affilio-api/internal/services"
	"github.com/gin-gonic/gin"
)

type appFixture struct {
	t         *testing.T
	db        *database.DB
	h         *HostedHandler
	r         *gin.Engine
	owner     *database.Owner
	cookie    *http.Cookie
	productID string
}

func setupConnectedApp(t *testing.T) *appFixture {
	t.Helper()
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	h, r, _ := hostedTestServer(t, db)
	offers := &OffersHandler{DB: db}
	maker := r.Group("/v1/maker", middleware.MakerKeyAuth(db, h.resource()))
	maker.POST("/products", (&ProductsHandler{DB: db}).Create)
	maker.POST("/products/:id/assess", (&AssessmentsHandler{DB: db, Engine: &services.ReadinessEngine{}}).Assess)
	maker.POST("/offers", offers.Create)
	maker.PATCH("/offers/:id", offers.Patch)
	owner, cookie := testOwnerSession(t, h, "merchant", "merchant@example.com")
	return &appFixture{t: t, db: db, h: h, r: r, owner: owner, cookie: cookie}
}

func (f *appFixture) connect() map[string]any {
	f.t.Helper()
	code, clientID := authorizeTestAgent(f.t, f.h, f.r, f.owner, f.cookie, "maker")
	rec, tokens := exchangeTestToken(f.t, f.h, f.r, code)
	if rec.Code != http.StatusOK {
		f.t.Fatalf("connect: %d %s", rec.Code, rec.Body)
	}
	tokens["client_id"] = clientID
	return tokens
}

func (f *appFixture) send(tokens map[string]any, method, path string, body map[string]any, want int) map[string]any {
	f.t.Helper()
	rec, out := postJSON(f.t, f.r, method, "/v1/maker"+path, body, bearerHeader(tokens["access_token"].(string)))
	if rec.Code != want {
		f.t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
	}
	return out
}

func (f *appFixture) listed(tokens map[string]any, tied bool) string {
	f.t.Helper()
	if f.productID == "" {
		f.productID = f.send(tokens, http.MethodPost, "/products", map[string]any{"name": "Blue mug", "website_url": "https://mugs.example"}, http.StatusOK)["id"].(string)
	}
	offer := f.send(tokens, http.MethodPost, "/offers", map[string]any{"product_id": f.productID, "commission_type": "percentage", "commission_value": 10, "pause_on_disconnect": tied}, http.StatusOK)
	id := offer["id"].(string)
	if err := f.db.UpdateOfferStatus(context.Background(), id, "listed"); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *appFixture) wantStatus(id, want string) {
	f.t.Helper()
	var status string
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT status FROM offers WHERE id=$1`, id).Scan(&status); err != nil {
		f.t.Fatal(err)
	}
	if status != want {
		f.t.Fatalf("status %s, want %s", status, want)
	}
}

func (f *appFixture) sweep(at time.Time, want int) {
	f.t.Helper()
	stats, err := SweepORPOutcomes(context.Background(), f.db, f.h.BaseURL, at)
	if err != nil || stats.Paused != want {
		f.t.Fatalf("paused %d, want %d: %v", stats.Paused, want, err)
	}
}

func (f *appFixture) disconnect(tokens map[string]any) {
	f.t.Helper()
	var grantID string
	if err := f.db.Pool.QueryRow(context.Background(), `SELECT id FROM oauth_grants WHERE client_id=$1`, tokens["client_id"]).Scan(&grantID); err != nil {
		f.t.Fatal(err)
	}
	rec := ownerForm(f.t, f.h, f.r, f.cookie, "/owner/grants/"+grantID+"/revoke", url.Values{"csrf": {f.owner.CSRF}})
	if rec.Code != http.StatusSeeOther {
		f.t.Fatalf("disconnect: %d %s", rec.Code, rec.Body)
	}
}

func TestDisconnectingAnAppPausesOnlyItsListings(t *testing.T) {
	f := setupConnectedApp(t)
	shop, otherShop := f.connect(), f.connect()
	tied, free, other := f.listed(shop, true), f.listed(shop, false), f.listed(otherShop, true)

	f.disconnect(shop)
	f.wantStatus(tied, "paused")
	f.wantStatus(free, "listed")
	f.wantStatus(other, "listed")

	f.send(otherShop, http.MethodPatch, "/offers/"+tied, map[string]any{"status": "listed"}, http.StatusOK)
	f.sweep(time.Now(), 0)
	f.wantStatus(tied, "listed")
}

func TestListingsPauseWhenAppAccessRunsOut(t *testing.T) {
	f := setupConnectedApp(t)
	shop := f.connect()
	id := f.listed(shop, true)
	f.sweep(time.Now().Add((database.AgentAccessDays-1)*24*time.Hour), 0)
	f.wantStatus(id, "listed")
	f.sweep(time.Now().Add((database.AgentAccessDays+1)*24*time.Hour), 1)
	f.wantStatus(id, "paused")
}

func TestReconnectedAppKeepsItsListings(t *testing.T) {
	f := setupConnectedApp(t)
	before := f.connect()
	id := f.listed(before, true)
	after := f.connect()
	f.send(after, http.MethodPatch, "/offers/"+id, map[string]any{"pause_on_disconnect": true}, http.StatusOK)
	f.disconnect(before)
	f.wantStatus(id, "listed")
	f.disconnect(after)
	f.wantStatus(id, "paused")
}

func TestReusedRefreshTokenPausesListings(t *testing.T) {
	f := setupConnectedApp(t)
	shop := f.connect()
	id := f.listed(shop, true)
	refresh := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {shop["refresh_token"].(string)}, "client_id": {shop["client_id"].(string)}, "resource": {f.h.resource()}}
	exchangeTestToken(t, f.h, f.r, refresh)
	f.wantStatus(id, "listed")
	if rec, _ := exchangeTestToken(t, f.h, f.r, refresh); rec.Code == http.StatusOK {
		t.Fatal("a used refresh token was accepted")
	}
	f.wantStatus(id, "paused")
}

func TestPauseOnDisconnectNeedsAConnectedApp(t *testing.T) {
	f := setupConnectedApp(t)
	id := f.listed(f.connect(), true)
	if _, err := f.db.Pool.Exec(context.Background(), `UPDATE makers SET api_key_hash=$1 WHERE id=(SELECT maker_id FROM products WHERE id=$2)`, services.HashAPIKey("merchant-key"), f.productID); err != nil {
		t.Fatal(err)
	}
	rec, _ := postJSON(t, f.r, http.MethodPatch, "/v1/maker/offers/"+id, map[string]any{"pause_on_disconnect": true}, map[string]string{"X-Maker-Key": "merchant-key"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a maker key tied an offer: %d %s", rec.Code, rec.Body)
	}
	f.sweep(time.Now().Add((database.AgentAccessDays+1)*24*time.Hour), 1)
}

func TestShopFactsNeedAConnectedApp(t *testing.T) {
	f := setupConnectedApp(t)
	tokens := f.connect()
	f.listed(tokens, true)
	if _, err := f.db.Pool.Exec(context.Background(), `UPDATE makers SET api_key_hash=$1 WHERE id=(SELECT maker_id FROM products WHERE id=$2)`, services.HashAPIKey("merchant-key"), f.productID); err != nil {
		t.Fatal(err)
	}
	path := "/products/" + f.productID + "/assess"
	facts := map[string]any{"shop_facts": map[string]any{"price": "20.00 EUR"}}
	rec, _ := postJSON(t, f.r, http.MethodPost, "/v1/maker"+path, facts, map[string]string{"X-Maker-Key": "merchant-key"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a maker key sent shop facts: %d %s", rec.Code, rec.Body)
	}
	f.send(tokens, http.MethodPost, path, facts, http.StatusOK)
}

func TestAnAppGivesBackItsAccess(t *testing.T) {
	for _, kind := range []string{"access_token", "refresh_token"} {
		t.Run(kind, func(t *testing.T) {
			f := setupConnectedApp(t)
			tokens := f.connect()
			id := f.listed(tokens, true)
			revoke := func(clientID string) {
				t.Helper()
				form := url.Values{"token": {tokens[kind].(string)}, "client_id": {clientID}}
				if rec := ownerForm(t, f.h, f.r, nil, "/oauth/revoke", form); rec.Code != http.StatusOK {
					t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
				}
			}
			revoke("another-client")
			f.wantStatus(id, "listed")
			revoke(tokens["client_id"].(string))
			f.wantStatus(id, "paused")
			revoke(tokens["client_id"].(string))
			f.send(tokens, http.MethodPost, "/offers", map[string]any{"product_id": f.productID}, http.StatusUnauthorized)
		})
	}
}
