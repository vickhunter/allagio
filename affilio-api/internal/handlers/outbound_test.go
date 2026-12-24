package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/chainpay"
	"affilio-api/internal/database"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
)

const hostedOrigin = "https://hosted.example"

func privateServer(t *testing.T) (string, <-chan string) {
	t.Helper()
	hits := make(chan string, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits <- r.Method + " " + r.URL.Path
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<title>Internal console</title><p>internal text that must stay inside the host</p>`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, hits
}

func requireNoHit(t *testing.T, hits <-chan string, wait time.Duration) {
	t.Helper()
	select {
	case hit := <-hits:
		t.Fatalf("a private address was called: %s", hit)
	case <-time.After(wait):
	}
}

func TestHostedArticleTextRefusesPrivateAddress(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	private, hits := privateServer(t)
	h, _, _ := hostedTestServer(t, db)
	o, _ := testOwnerSession(t, h, "article-owner", "article-owner@example.com")
	siteID := createTestSite(t, db, "article-private-key", "127.0.0.1", "Local")
	if _, err := db.Pool.Exec(context.Background(), `UPDATE owners SET site_id=$2 WHERE id=$1`, o.ID, siteID); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.POST("/article-text", func(c *gin.Context) { c.Set("site_id", siteID) }, (&PlacementsHandler{DB: db, BaseURL: hostedOrigin}).ArticleText)
	rec, _ := postJSON(t, r, http.MethodPost, "/article-text", map[string]any{"surface_url": private + "/post"}, nil)
	if rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), "internal text") {
		t.Fatalf("article text %d %s", rec.Code, rec.Body.String())
	}
	requireNoHit(t, hits, 0)
}

func TestHostedWebhookRefusesPrivateAddress(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	private, hits := privateServer(t)
	h, _, _ := hostedTestServer(t, db)
	o, _ := testOwnerSession(t, h, "notify-owner", "notify-owner@example.com")
	makerID, _ := createTestMaker(t, db)
	if ok, err := db.BindOwnerAccount(context.Background(), o.ID, "maker", makerID); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := db.SetOwnerNotify(context.Background(), o.ID, private, "secret"); err != nil {
		t.Fatal(err)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	(&AssessmentsHandler{DB: db, BaseURL: hostedOrigin}).notifyOwner(c, &database.Product{MakerID: makerID}, services.ReadinessResult{})
	requireNoHit(t, hits, time.Second)
}

func TestHostedNotifyFormRefusesLoopback(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	h, _, _ := hostedTestServer(t, db)
	o, _ := testOwnerSession(t, h, "form-owner", "form-owner@example.com")
	for _, tc := range []struct {
		base, url string
		status    int
	}{
		{hostedOrigin, "https://hooks.example.com/x", http.StatusSeeOther},
		{hostedOrigin, "http://127.0.0.1:8080/x", http.StatusBadRequest},
		{hostedOrigin, "https://localhost/x", http.StatusBadRequest},
		{hostedOrigin, "http://localhost.example.com/x", http.StatusBadRequest},
		{"http://127.0.0.1:8080", "http://localhost:9000/x", http.StatusSeeOther},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/owner/notify", strings.NewReader(url.Values{"url": {tc.url}}.Encode()))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		c.Set("owner", o)
		(&HostedHandler{DB: db, BaseURL: tc.base}).SaveNotifyForm(c)
		if c.Writer.Status() != tc.status {
			t.Errorf("%s on %s: %d, want %d", tc.url, tc.base, c.Writer.Status(), tc.status)
		}
	}
}

func TestDiscoveryAndLandingProbeRefusePrivateAddress(t *testing.T) {
	private, hits := privateServer(t)
	out := services.EnrichDiscoveryWithMetadata(context.Background(), "program.example", private+"/partners", nil)
	if strings.Contains(out.SuggestedName, "Internal") {
		t.Errorf("private page title was read: %q", out.SuggestedName)
	}
	if probeLanding(private + "/landing") {
		t.Error("a private landing page counted as up")
	}
	requireNoHit(t, hits, 0)
}

func TestX402SettlesOnlyOnMainnet(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	h, _, _ := hostedTestServer(t, db)
	payee, _ := testOwnerSession(t, h, "x402-payee", "x402-payee@example.com")
	for _, network := range chainpay.NetworkIDs {
		if err := db.SetORPPayoutWallet(ctx, payee.ID, network, chainTestWallet); err != nil {
			t.Fatal(err)
		}
	}
	payout := database.ORPPayout{Rail: chainpay.RailX402, State: "payable", PayeeOwner: payee.ID, AmountMinor: 1500, Currency: "USD"}
	targets, err := payToFor(ctx, db, payout)
	if err != nil || len(targets) != 1 || targets[0].(map[string]any)["network"] != "eip155:8453" {
		t.Errorf("x402 pay_to = %v (%v)", targets, err)
	}
	if _, _, message, err := refProblem(ctx, db, payout, "eip155:84532:"+chainTestTx); err != nil || message == "" {
		t.Errorf("a test network settled an x402 payout: %q (%v)", message, err)
	}
	payout.Rail = "usdc.base-sepolia"
	if _, _, message, err := refProblem(ctx, db, payout, chainTestTx); err != nil || message != "" {
		t.Errorf("the named test rail was refused: %q (%v)", message, err)
	}
}
