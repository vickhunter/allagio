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

func TestOwnerDealPerformance(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	h := &HostedHandler{DB: db}
	r := gin.New()
	h.Mount(r)
	owner, cookie := testOwnerSession(t, h, "performance", "performance@example.com")
	_, outsider := testOwnerSession(t, h, "other", "other@example.com")
	payer, payerCookie := testOwnerSession(t, h, "partner", "partner@example.com")
	partner := payer.ID
	ctx := context.Background()
	addDeal := func(id, terms string) {
		t.Helper()
		insertORPDeal(t, db, id, terms, owner.ID, "orp:allagio.test/"+owner.ID, partner, "orp:allagio.test/"+partner, "active")
	}
	addPayout := func(id, deal, currency string, amount int64, state, chainStatus, rail, network, created, checked string) {
		t.Helper()
		_, err := db.Pool.Exec(ctx, `
INSERT INTO orp_payouts (id, deal_id, obligation, payer_owner, payer_party, payee_owner, payee_party,
	state, chain_status, rail, chain_tx, amount_minor, currency, basis, created_at, chain_checked_at)
VALUES ($1, $2, $1, $3, 'payer', $4, 'payee', $5, $6, $7, $8 || ':' || md5($1) || md5($2), $9, $10, 'deal',
	$11::date, $12::date)`, id, deal, partner, owner.ID, state, chainStatus, rail, network, amount, currency, created, checked)
		if err != nil {
			t.Fatal(err)
		}
	}
	pay := func(id, deal, currency string, amount int64, state string) {
		t.Helper()
		addPayout(id, deal, currency, amount, state, "verified", "usdc.base", "eip155:8453", "2026-01-01", "2026-01-02")
	}
	addDeal("mixed", `{"title":"Newsletter","categories":["marketing","writing"]}`)
	addDeal("another", `{"title":"Product launch","categories":["marketing"]}`)
	addDeal("uncategorized", `{"title":"No category"}`)
	addDeal("test_title", `{"title":" TEST newsletter "}`)
	addDeal("fixture", `{"title":"Fixture"}`)
	addDeal("sepolia", `{"title":"Testnet"}`)
	addDeal("pending", `{"title":"Pending transfer"}`)
	addDeal("reversed", `{"title":"Reversed transfer"}`)
	addDeal("outside", `{"title":"Outside date window","categories":["writing"]}`)
	addDeal("many", `{"title":"Many seats","categories":["writing"]}`)

	if _, err := db.Pool.Exec(ctx, `UPDATE orp_deals SET tracking=$1 WHERE id='mixed'`, `{
		"tracking":[{"obligation":"place"}],
		"clicks":[{"class":"human","at":"2026-01-01T00:00:00Z"},
			{"class":"human","at":"2026-01-02T00:00:00Z"},
			{"class":"human","at":"2026-01-03T00:00:00Z"},
			{"class":"human","at":"2025-12-31T23:59:59Z"},
			{"class":"test","at":"2026-01-01T00:00:00Z"},
			{"class":"repeat","at":"2026-01-02T00:00:01Z"}]
	}`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE orp_deals SET tracking='{"tracking":[{"obligation":"place"}],"clicks":null}' WHERE id='another';
		UPDATE orp_deals SET obligations='[{"test_fixture":true}]' WHERE id='fixture'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE orp_deals SET offerer_owner=acceptor_owner,
		parties=jsonb_build_object('seats', jsonb_build_array(jsonb_build_object('owner', $1::text)))
		WHERE id='many'`, owner.ID); err != nil {
		t.Fatal(err)
	}
	pay("mixed-usd", "mixed", "USD", 100, "paid")
	pay("mixed-eur", "mixed", "EUR", 200, "paid")
	pay("another-usd", "another", "USD", 300, "paid")
	pay("known-zero", "uncategorized", "USD", 0, "paid")
	pay("fixture-title", "test_title", "USD", 500, "paid")
	pay("fixture-proof", "fixture", "USD", 500, "paid")
	addPayout("sep", "sepolia", "USD", 600, "paid", "verified", "x402", "eip155:84532", "2026-01-01", "2026-01-02")
	addPayout("pending", "pending", "USD", 650, "sent", "pending", "usdc.base", "eip155:8453", "2026-01-01", "2026-01-02")
	pay("reversed", "reversed", "USD", 700, "reversed")
	pay("mixed-reversed", "mixed", "USD", 800, "reversed")
	pay("mixed-failed", "mixed", "USD", 900, "failed")
	addPayout("outside", "outside", "USD", 1000, "paid", "verified", "usdc.base", "eip155:8453", "2026-01-03", "2026-01-03")
	addPayout("settled-only", "many", "USD", 400, "paid", "verified", "x402", "eip155:8453", "2025-12-01", "2026-01-01")

	get := func(path string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	const endpoint = "/owner/api/deal-performance"
	const window = endpoint + "?from=2026-01-01&to=2026-01-03"
	if rec := get(window, nil); rec.Code != http.StatusFound {
		t.Fatalf("signed-out request: %d, want redirect", rec.Code)
	}
	if rec := get(window, outsider); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"rows":[]`) {
		t.Fatalf("nonparticipant: %d %s", rec.Code, rec.Body.String())
	}
	for _, query := range []string{"group_by=offer", "from=January", "to=2026-02-29", "from=2026-01-03&to=2026-01-03"} {
		if rec := get(endpoint+"?"+query, cookie); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", query, rec.Code)
		}
	}
	read := func(group string, session *http.Cookie) []database.DealPerformanceRow {
		t.Helper()
		rec := get(window+"&group_by="+group, session)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("report: %d %s", rec.Code, rec.Body.String())
		}
		var payload struct {
			From, To string
			Group    string `json:"group_by"`
			Rows     []database.DealPerformanceRow
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if payload.From != "2026-01-01" || payload.To != "2026-01-03" || payload.Group != group {
			t.Fatalf("report window/group: %s", rec.Body.String())
		}
		for _, key := range []string{"verified_conversions", "marketing_spend_minor", "attributed_net_revenue_minor", "roas"} {
			if count := strings.Count(rec.Body.String(), `"`+key+`":null`); count != len(payload.Rows) {
				t.Errorf("%s should be explicit null on every row: %s", key, rec.Body.String())
			}
		}
		return payload.Rows
	}
	check := func(row database.DealPerformanceRow, id, category, currency string, clicks, earned, settled int64) {
		t.Helper()
		if row.DealID != id || row.Category != category ||
			(currency == "" && row.Currency != nil || currency != "" && (row.Currency == nil || *row.Currency != currency)) {
			t.Errorf("row identity: %+v; want %q/%q/%q", row, id, category, currency)
		}
		for _, metric := range []struct {
			name string
			got  *int64
			want int64
		}{{"clicks", row.Clicks, clicks}, {"earned", row.CommissionEarnedMinor, earned}, {"settled", row.PayoutSettledMinor, settled}} {
			if metric.want < 0 && metric.got != nil || metric.want >= 0 && (metric.got == nil || *metric.got != metric.want) {
				t.Errorf("%s/%s/%s: got %v, want %d (-1 means null)", id, category, metric.name, metric.got, metric.want)
			}
		}
	}
	deals := read("deal", cookie)
	if len(deals) != 6 {
		t.Fatalf("got %d deal rows, want 6: %+v", len(deals), deals)
	}
	check(deals[0], "another", "marketing", "USD", 0, 300, 300)
	check(deals[1], "mixed", "marketing", "EUR", -1, 200, 200)
	check(deals[2], "mixed", "marketing", "USD", -1, 100, 100)
	check(deals[3], "mixed", "marketing", "", 2, -1, -1)
	check(deals[4], "uncategorized", "uncategorized", "USD", -1, 0, 0)
	check(deals[5], "many", "writing", "USD", -1, -1, 400)

	categories := read("category", cookie)
	if len(categories) != 5 {
		t.Fatalf("got %d category rows, want 5: %+v", len(categories), categories)
	}
	check(categories[0], "", "marketing", "EUR", -1, 200, 200)
	check(categories[1], "", "marketing", "USD", 0, 400, 400)
	check(categories[2], "", "marketing", "", 2, -1, -1)
	check(categories[3], "", "uncategorized", "USD", -1, 0, 0)
	check(categories[4], "", "writing", "USD", -1, -1, 400)

	t.Run("payer", func(t *testing.T) {
		for _, group := range []string{"deal", "category"} {
			rows := read(group, payerCookie)
			wantRows := 5
			if group == "category" {
				wantRows = 4
			}
			if len(rows) != wantRows {
				t.Fatalf("%s: got %d rows, want %d", group, len(rows), wantRows)
			}
			for _, row := range rows {
				if row.CommissionEarnedMinor != nil || row.PayoutSettledMinor != nil {
					t.Errorf("%s: payer saw outgoing payout values on %s/%s", group, row.DealID, row.Category)
				}
			}
		}
	})
}
