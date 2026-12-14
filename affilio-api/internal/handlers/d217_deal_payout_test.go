package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestD217PayoutBlockUsesModeAndPlaceCopy(t *testing.T) {
	placeView := ownerDealDetail{ownerDeal: ownerDeal{Payout: ownerDealPayoutSummary{Mode: "test", State: "none"}, Title: "A place"}}
	place := payoutBlock(placeView)
	if !strings.Contains(place, "No payout for this kind of deal.") || strings.Contains(place, "<table") || strings.Contains(place, "data-conversions") {
		t.Fatalf("place copy: %s", place)
	}
	pay := ownerDealDetail{
		ownerDeal: ownerDeal{
			Payout: ownerDealPayoutSummary{Mode: "live", State: "pending"},
			Terms:  map[string]any{"obligations": []any{map[string]any{"action": "pay"}}},
		},
		Conversions: 1,
		Earned:      &ownerDealMoney{Currency: "EUR", AmountMinor: 1200},
	}
	live := payoutBlock(pay)
	for _, want := range []string{"Waiting to be paid.", "Live.", "1 conversion.", "Earned 12.00 EUR."} {
		if !strings.Contains(live, want) {
			t.Fatalf("live page missing %q\n%s", want, live)
		}
	}
	if strings.Contains(live, "Test mode") || strings.Contains(live, "<table") {
		t.Fatalf("live page invented a test chip or a table: %s", live)
	}
	page := humanDealPage(placeView, nil)
	if !strings.Contains(page, `class="pill">Test mode</span>`) {
		t.Fatal("test mode chip missing")
	}
	livePage := humanDealPage(pay, nil)
	if strings.Contains(livePage, "Test mode") {
		t.Fatal("live page shows the test chip")
	}
}

func TestD217DealPagesReadPayoutModeAndOutcomes(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey, PendingDiscoverySet: true, PendingDiscovery: true}
	r := mountORP(entry, &ORPHost{Entry: entry})
	makerToken, maker := joinParty(t, r)
	pubToken, publisher := joinParty(t, r)
	makerID, makerKey := createTestMaker(t, db)
	if _, err := db.Pool.Exec(context.Background(), "UPDATE owners SET maker_id=$1 WHERE id=$2", makerID, ownerOfParty(maker)); err != nil {
		t.Fatal(err)
	}
	setPlacementPublish(t, db, ownerOfParty(maker), "auto")
	setPlacementPublish(t, db, ownerOfParty(publisher), "auto")
	(&HostedHandler{DB: db, BaseURL: entry.BaseURL}).Mount(r)
	cookie, _ := sessionForOwner(t, db, ownerOfParty(publisher), entry.BaseURL)

	placeRec, listed := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("offer", "m_d217_offer_place", maker, map[string]any{"terms": testTerms()}), bearerHeader(makerToken))
	if placeRec.Code != http.StatusOK || listed["type"] != "offer" {
		t.Fatalf("place offer: %d %s", placeRec.Code, placeRec.Body)
	}
	placeOffer := listed["body"].(map[string]any)
	placeRec, accepted := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("accept", "m_d217_accept_place", publisher, map[string]any{"offer": placeOffer["id"], "terms_hash": placeOffer["terms_hash"]}), bearerHeader(pubToken))
	if placeRec.Code != http.StatusOK || accepted["type"] != "deal" {
		t.Fatalf("place accept: %d %s", placeRec.Code, placeRec.Body)
	}
	placeID := accepted["deal"].(string)
	assertOwnerPayout(t, r, cookie, placeID, "none")
	assertOwnerDealEarnings(t, r, cookie, placeID, 0, nil, nil)
	placeHTML := ownerDealHTML(t, r, cookie, placeID)
	if !strings.Contains(placeHTML, "No payout for this kind of deal.") || strings.Contains(placeHTML, "<table") {
		t.Fatalf("place page: %s", placeHTML)
	}
	if !strings.Contains(placeHTML, "Test mode") {
		t.Fatal("place deal is test mode and should show that chip")
	}

	terms := paidTerms("")
	ops := terms["obligations"].([]any)
	ops[1] = map[string]any{"id": "commission", "action": "pay", "by": "offerer", "per": "conversion", "rate_bps": 2000}
	payRec, listed := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("offer", "m_d217_offer_pay", maker, map[string]any{"terms": terms}), bearerHeader(makerToken))
	if payRec.Code != http.StatusOK || listed["type"] != "offer" {
		t.Fatalf("pay offer: %d %s", payRec.Code, payRec.Body)
	}
	payOffer := listed["body"].(map[string]any)
	payRec, accepted = postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("accept", "m_d217_accept_pay", publisher, map[string]any{"offer": payOffer["id"], "terms_hash": payOffer["terms_hash"]}), bearerHeader(pubToken))
	if payRec.Code != http.StatusOK || accepted["type"] != "deal" {
		t.Fatalf("pay accept: %d %s", payRec.Code, payRec.Body)
	}
	payID := accepted["deal"].(string)
	payRec, active := postJSON(t, r, http.MethodPost, "/orp/deals/"+payID+"/activate", nil, bearerHeader(pubToken))
	if payRec.Code != http.StatusOK || active["body"].(map[string]any)["state"] != "active" {
		t.Fatalf("activate: %d %s", payRec.Code, payRec.Body)
	}
	assertOwnerDealEarnings(t, r, cookie, payID, 0, nil, nil)
	if emptyHTML := ownerDealHTML(t, r, cookie, payID); !strings.Contains(emptyHTML, "Nothing earned yet.") {
		t.Fatalf("empty pay page: %s", emptyHTML)
	}
	clickForDeal(t, r, payID, pubToken)
	key := map[string]string{"X-Maker-Key": makerKey}
	basis := map[string]any{"client_id": "d217-order-1", "amount_minor": 6000, "currency": "EUR"}
	payRec, result := postJSON(t, r, http.MethodPost, "/v1/deals/"+payID+"/conversions/simulate", basis, key)
	if payRec.Code != http.StatusCreated || result["amount_minor"] != float64(1200) {
		t.Fatalf("simulate: %d %s", payRec.Code, payRec.Body)
	}
	assertOwnerPayout(t, r, cookie, payID, "pending")
	payHTML := ownerDealHTML(t, r, cookie, payID)
	for _, want := range []string{"Test mode", "Waiting to be paid.", "1 conversion.", "Earned 12.00 EUR."} {
		if !strings.Contains(payHTML, want) {
			t.Fatalf("pay page missing %q\n%s", want, payHTML)
		}
	}
	if strings.Contains(payHTML, "No payout for this kind of deal.") || strings.Contains(payHTML, "<table") || strings.Contains(payHTML, "10% of commission") {
		t.Fatalf("pay page copy: %s", payHTML)
	}
	detail, _ := serveCookie(t, r, http.MethodGet, "/owner/api/deals/"+payID, cookie, nil)
	if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), `"mode":"test"`) || !strings.Contains(detail.Body.String(), `"state":"pending"`) {
		t.Fatalf("deal api: %d %s", detail.Code, detail.Body.String())
	}
	eur := map[string]any{"amount_minor": float64(1200), "currency": "EUR"}
	assertOwnerDealEarnings(t, r, cookie, payID, 1, eur, nil)

	basis = map[string]any{"client_id": "d217-order-2", "amount_minor": 3500, "currency": "USD"}
	payRec, result = postJSON(t, r, http.MethodPost, "/v1/deals/"+payID+"/conversions/simulate", basis, key)
	if payRec.Code != http.StatusCreated || result["amount_minor"] != float64(700) {
		t.Fatalf("simulate USD: %d %s", payRec.Code, payRec.Body)
	}
	usd := map[string]any{"amount_minor": float64(700), "currency": "USD"}
	assertOwnerDealEarnings(t, r, cookie, payID, 2, nil, []any{eur, usd})
	mixedHTML := ownerDealHTML(t, r, cookie, payID)
	for _, want := range []string{"2 conversions.", "Earned 12.00 EUR.", "Earned 7.00 USD."} {
		if !strings.Contains(mixedHTML, want) {
			t.Fatalf("mixed pay page missing %q\n%s", want, mixedHTML)
		}
	}
}

func assertOwnerDealEarnings(t *testing.T, r http.Handler, cookie *http.Cookie, id string, count int, earned, byCurrency any) {
	t.Helper()
	rec, data := serveCookie(t, r, http.MethodGet, "/owner/api/deals/"+id, cookie, nil)
	deal, _ := data["deal"].(map[string]any)
	if rec.Code != http.StatusOK || deal == nil {
		t.Fatalf("deal api: %d %s", rec.Code, rec.Body)
	}
	if got := deal["conversions"]; got != float64(count) {
		t.Errorf("deal conversions = %v, want %d", got, count)
	}
	if got, present := deal["earned"]; !present || !reflect.DeepEqual(got, earned) {
		t.Errorf("deal earned = %v (present: %t), want %v", got, present, earned)
	}
	if got, present := deal["earned_by_currency"]; present != (byCurrency != nil) || !reflect.DeepEqual(got, byCurrency) {
		t.Errorf("deal earned_by_currency = %v (present: %t), want %v", got, present, byCurrency)
	}
	if _, present := deal["earned_minor"]; present {
		t.Errorf("deal api returned legacy earned_minor: %s", rec.Body)
	}
}

func ownerDealHTML(t *testing.T, r http.Handler, cookie *http.Cookie, id string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/owner/deals/"+id, nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("deal page %s: %d %s", id, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}
