package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"affilio-api/internal/database"
	"github.com/gin-gonic/gin"
)

func TestPublicStatsCountsOnlyWhatIsListed(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	seedListedThings(t, db)
	r := gin.New()
	r.GET("/v1/stats", (&AgentEntry{DB: db}).PublicStats)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/stats", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("stats: %d %s", w.Code, w.Body.String())
	}
	var got database.PublicCounts
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("stats body: %v", err)
	}
	want := database.PublicCounts{Offers: 3, Products: 1, Places: 1, Requests: 1, OwnerOffers: 2, Programs: 2}
	if got != want {
		t.Fatalf("stats %+v, want %+v", got, want)
	}
}

func TestPlainPagesSayWhatIsListed(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	seedListedThings(t, db)
	const assets = "../../../affilio-wp/admin/build"
	listed := gin.New()
	(&HostedHandler{BaseURL: "http://127.0.0.1:8080", AssetsPath: assets, DownloadsPath: t.TempDir(), DB: db}).Mount(listed)
	noDatabase := mountBuiltLanding(t, assets)

	get := func(r *gin.Engine, path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, w.Code)
		}
		if strings.Contains(w.Body.String(), "%LISTED_") {
			t.Fatalf("%s shows an unfilled count", path)
		}
		return w.Body.String()
	}
	for _, name := range plainPages {
		for _, path := range []string{"/" + name, "/" + name + "/", "/landing-v9/" + name + "/", "/landing-v9/" + name + "/index.html"} {
			get(listed, path)
		}
		get(listed, "/landing-v9/"+name+".md")
		text := get(listed, "/"+name+".md")
		for _, line := range []string{"open to a mention: 1\n", "look for a mention: 1\n", "listed by their owners: 2\n", "from public pages: 2\n"} {
			if !strings.Contains(text, line) {
				t.Errorf("%s misses %q", name, line)
			}
		}
		if text := get(noDatabase, "/"+name+".md"); !strings.Contains(text, "open to a mention: unknown\n") {
			t.Errorf("%s hides that it could not count", name)
		}
	}
}

// seedListedThings adds, for each public count, what it includes next to what
// it leaves out.
func seedListedThings(t *testing.T, db *database.DB) {
	t.Helper()
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	makerID, err := db.CreateMaker(ctx, "hash", "pref", "counts@example.com", "Counted Maker")
	if err != nil {
		t.Fatal(err)
	}
	var productID, ownerID string
	if err := db.Pool.QueryRow(ctx, `INSERT INTO products(maker_id,name,website_url,product_type,primary_category)
VALUES($1,'Counted Product','https://counted.example.com','saas','devtools') RETURNING id`, makerID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(ctx, `INSERT INTO owners(issuer,subject,email,name) VALUES('test','counts','counts@example.com','Counted Owner') RETURNING id`).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO offers(product_id,status,commission_type,commission_value,landing_url,listing_trust,seed_program_id,last_checked,source_url)
VALUES($1,'listed','percentage',30,'https://counted.example.com','verified',NULL,NULL,''),
($1,'draft','percentage',30,'https://counted.example.com','verified',NULL,NULL,''),
($1,'listed','percentage',30,'https://counted.example.com','unverified','one',NOW(),'https://counted.example.com'),
($1,'listed','percentage',30,'https://counted.example.com','unverified','two',NOW(),'https://counted.example.com')`, productID)
	exec(`INSERT INTO orp_offers(id,owner_id,party,terms,terms_hash,created_at,listed,expires_at)
VALUES('off_open',$1,'p','{}','h',NOW(),true,NULL),
('off_hidden',$1,'p','{}','h',NOW(),false,NULL),
('off_over',$1,'p','{}','h',NOW(),true,NOW()-interval '1 day')`, ownerID)
	exec(`INSERT INTO orp_spaces(id,owner_id,party,space,listed,withdrawn_at)
VALUES('sp_open',$1,'p','{}',true,NULL),
('sp_hidden',$1,'p','{}',false,NULL),
('sp_gone',$1,'p','{}',true,NOW())`, ownerID)
	exec(`INSERT INTO requests(id,owner_id,party,body,waiting,created_at,asked_at,expires_at,closed_at)
VALUES('req_open',$1,'p','{}',false,NOW(),NOW(),NOW()+interval '1 day',NULL),
('req_waiting',$1,'p','{}',true,NOW(),NOW(),NULL,NULL),
('req_over',$1,'p','{}',false,NOW(),NOW(),NOW()-interval '1 day',NULL),
('req_closed',$1,'p','{}',false,NOW(),NOW(),NOW()+interval '1 day',NOW())`, ownerID)
}

func TestPublicOffersListsOnlyListed(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	makerID, err := db.CreateMaker(context.Background(), "hash", "pref", "feed@example.com", "Feed Maker")
	if err != nil {
		t.Fatal(err)
	}
	var productID string
	if err := db.Pool.QueryRow(context.Background(), `INSERT INTO products(maker_id,name,website_url,product_type,primary_category)
VALUES($1,'Feed Product','https://feed.example.com','saas','devtools') RETURNING id`, makerID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	var listedID string
	if err := db.Pool.QueryRow(context.Background(), `INSERT INTO offers(product_id,status,commission_type,commission_value,landing_url,listing_trust)
VALUES($1,'listed','percentage',30,'https://feed.example.com','verified') RETURNING id`, productID).Scan(&listedID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(context.Background(), `INSERT INTO offers(product_id,status,commission_type,commission_value,landing_url,listing_trust)
VALUES($1,'draft','percentage',40,'https://feed.example.com','verified')`, productID); err != nil {
		t.Fatal(err)
	}
	entry := &AgentEntry{DB: db}
	r := gin.New()
	r.GET("/v1/offers", entry.PublicOffers)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/offers", nil))
	if w.Code != 200 {
		t.Fatalf("offers feed: %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Offers []struct {
			OfferID string `json:"offer_id"`
		} `json:"offers"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("offers body: %v", err)
	}
	if len(body.Offers) != 1 || body.Offers[0].OfferID != listedID {
		t.Fatalf("expected only the listed offer, got %s", w.Body.String())
	}
}
