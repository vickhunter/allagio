package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"affilio-api/internal/database"
)

func TestWorkspaceBrowser(t *testing.T) {
	if os.Getenv("AFFILIO_WORKSPACE_BROWSER") != "1" {
		t.Skip("set AFFILIO_WORKSPACE_BROWSER=1 to run browser integration")
	}
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := gin.New()
	server := httptest.NewUnstartedServer(r)
	base := "http://" + server.Listener.Addr().String()
	assets := os.Getenv("AFFILIO_WORKSPACE_ASSETS")
	if assets == "" {
		assets = "../../../affilio-wp/admin/build"
	}
	h := &HostedHandler{DB: db, BaseURL: base, LoopbackURL: base, AssetsPath: assets, DownloadsPath: os.Getenv("AFFILIO_WORKSPACE_DOWNLOADS"), Login: &fakeOwnerLogin{}, Deals: &ORPHost{Entry: &AgentEntry{DB: db, BaseURL: base}}}
	if err := h.LoadWorkspace(); err != nil {
		t.Fatal(err)
	}
	h.Mount(r)
	server.Start()
	defer server.Close()
	builder, builderCookie := linkedMaker(t, h, "browser-builder")
	publisher, publisherCookie := testOwnerSession(t, h, "browser-publisher", "publisher@example.com")
	if err := db.CreateOwnerAccount(context.Background(), publisher, "publisher", "publisher.example.com", "browser-publisher-key", "browser"); err != nil {
		t.Fatal(err)
	}
	h.OperatorID = builder.ID
	_, key := createTestMaker(t, db)
	listedOffer(t, db, newRevenueRouter(db), key)
	if _, err := db.Pool.Exec(context.Background(), `UPDATE product_connections SET configuration_verified_at=NOW()`); err != nil {
		t.Fatal(err)
	}
	var payoutID string
	if err := db.Pool.QueryRow(context.Background(), `INSERT INTO payouts(site_id,maker_id,amount,currency,method,status,payment_mode) SELECT site_id,$2,10,'USD','manual','pending','live' FROM owners WHERE id=$1 RETURNING id`, publisher.ID, builder.MakerID).Scan(&payoutID); err != nil {
		t.Fatal(err)
	}
	// Payouts default to 'ask' since the step-approval feature: a human owner
	// reporting or confirming a payment would queue an operator approval. This
	// journey exercises the auto flow end-to-end, so the publisher site opts
	// into auto payout. The ask path is covered by step_modes_payout_test.go.
	// The new site row already stores offer_match as auto. SaveStepModes fills
	// every empty field as ask, so a struct that names only payout would hold
	// Find and the Placements page would not show the offer.
	var publisherSiteID string
	if err := db.Pool.QueryRow(context.Background(), `SELECT site_id::text FROM owners WHERE id=$1`, publisher.ID).Scan(&publisherSiteID); err != nil {
		t.Fatal(err)
	}
	optPublisherPayoutAuto(t, db, publisher.ID, publisherSiteID)
	if _, err := db.Pool.Exec(context.Background(), `
INSERT INTO orp_deals(id,offerer_owner,acceptor_owner,offerer_party,acceptor_party,terms,terms_hash,state,waiting,obligations,created_at,updated_at)
VALUES('deal_browser',$1,$2,'orp:test/maker',$3,
'{"title":"Mention in a tutorial","disclosure":{"label":"Sponsored"},"obligations":[{"id":"place","by":"acceptor","action":"place","space":{"kinds":["web.article"]},"destination":"https://inboxpilot.example/","proof":["link"]},{"id":"pay","by":"offerer","action":"pay","per":"deal","amount":{"amount_minor":9000,"currency":"EUR"},"after":"place"}]}',
'sha256-browser','awaiting',jsonb_build_object('party',$3::text,'step','accept','escalation','esc_browser','reasons',jsonb_build_array('step_ask')),
'[{"id":"place","state":"pending"},{"id":"pay","state":"pending"}]',NOW(),NOW())`,
		builder.ID, publisher.ID, "orp:"+server.Listener.Addr().String()+"/"+publisher.ID); err != nil {
		t.Fatal(err)
	}
	fixture := map[string]any{"base": base, "builder": builderCookie, "publisher": publisherCookie, "payout": payoutID, "screenshots": os.Getenv("AFFILIO_WORKSPACE_SCREENSHOTS")}
	t.Run("journey", func(t *testing.T) {
		runWorkspaceBrowser(t, fixture, 180*time.Second)
	})
	negative := map[string]any{}
	for key, value := range fixture {
		negative[key] = value
	}
	negative["mode"] = "negative"
	negative["screenshots"] = ""
	t.Run("missing_content", func(t *testing.T) {
		runWorkspaceBrowser(t, negative, 60*time.Second)
	})
}

// TestWorkspacePayoutOptInStillFindsOffer is the Placements search the browser
// journey runs after it opts the publisher payout step into auto. A partial
// save that only names payout turns every other step into ask, so Find is
// held and the page shows "No relevant offers yet." instead of InboxPilot.
func TestWorkspacePayoutOptInStillFindsOffer(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := &HostedHandler{DB: db, BaseURL: "http://127.0.0.1", LoopbackURL: "http://127.0.0.1", Login: &fakeOwnerLogin{}}
	h.Mount(r)
	publisher, cookie := testOwnerSession(t, h, "journey-publisher", "journey-publisher@example.com")
	if err := db.CreateOwnerAccount(context.Background(), publisher, "publisher", "publisher.example.com", "journey-publisher-key", "browser"); err != nil {
		t.Fatal(err)
	}
	_, key := createTestMaker(t, db)
	listedOffer(t, db, newRevenueRouter(db), key)
	if _, err := db.Pool.Exec(context.Background(), `UPDATE product_connections SET configuration_verified_at=NOW()`); err != nil {
		t.Fatal(err)
	}
	var siteID string
	if err := db.Pool.QueryRow(context.Background(), `SELECT site_id::text FROM owners WHERE id=$1`, publisher.ID).Scan(&siteID); err != nil {
		t.Fatal(err)
	}
	optPublisherPayoutAuto(t, db, publisher.ID, siteID)
	modes, err := db.LoadStepModes(context.Background(), publisher.ID, siteID)
	if err != nil {
		t.Fatal(err)
	}
	rec := ownerJSON(t, h, r, cookie, publisher.CSRF, http.MethodPost, "/owner/api/opportunities", map[string]any{
		"context":     "InboxPilot email inbox productivity tutorial for developers.",
		"surface_url": "https://publisher.example.com/tutorial",
	})
	if modes.OfferMatch != database.ModeAuto || rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "InboxPilot") {
		t.Fatalf("offer_match=%s placements search = %d %s", modes.OfferMatch, rec.Code, rec.Body.String())
	}
}

// optPublisherPayoutAuto stores payout as auto and leaves the other saved
// steps as they were loaded. A new publisher site keeps offer_match auto.
func optPublisherPayoutAuto(t *testing.T, db *database.DB, ownerID, siteID string) {
	t.Helper()
	modes, err := db.LoadStepModes(context.Background(), ownerID, siteID)
	if err != nil {
		t.Fatal(err)
	}
	modes.Payout = database.ModeAuto
	if err := db.SaveStepModes(context.Background(), ownerID, siteID, modes); err != nil {
		t.Fatal(err)
	}
}

func runWorkspaceBrowser(t *testing.T, fixture map[string]any, timeout time.Duration) {
	t.Helper()
	body, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join("../../../affilio-wp/e2e", "workspace.mjs"))
	cmd.Stdin = bytes.NewReader(body)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("browser integration: %v\n%s", err, output)
	}
	t.Log(string(output))
}
