package handlers

import (
	"encoding/hex"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/database"
	"github.com/gin-gonic/gin"
)

func TestPublicApplyURLStripsTrackingParams(t *testing.T) {
	keys := []string{"ref", "via", "aff", "affiliate", "aff_id", "affid", "partner", "referral", "referrer", "utm_source", "utm_medium", "utm_campaign", "utm_content", "utm_term"}
	for _, key := range keys {
		for _, rawKey := range []string{key, strings.ToUpper(key), key + "&" + key} {
			raw := "https://apply.example/field?" + strings.ReplaceAll(rawKey, "&", "=1&") + "=1&color=blue#notes"
			if strings.Count(rawKey, "&") == 0 {
				raw = "https://apply.example/field?" + rawKey + "=1&color=blue#notes"
			}
			got := publicApplyURL(raw)
			if got != "https://apply.example/field?color=blue#notes" {
				t.Fatalf("%s -> %s", raw, got)
			}
			if trackingQueryKey(key) == false {
				t.Fatalf("key %s was not classified", key)
			}
		}
	}
	encoded := []struct{ raw, want string }{
		{"https://apply.example/field?%72ef=secret&color=blue", "https://apply.example/field?color=blue"},
		{"https://apply.example/field?%2572ef=x&color=blue", "https://apply.example/field?color=blue"},
		{"https://apply.example/field?%252572ef=x&color=blue", "https://apply.example/field?color=blue"},
		{"https://apply.example/field?%2552EF=x&color=blue", "https://apply.example/field?color=blue"},
		{"https://apply.example/field?utm%255Fsource=x&color=blue", "https://apply.example/field?color=blue"},
		{"https://apply.example/field?%252525252572ef=x&color=blue", "https://apply.example/field?color=blue"},
		{"https://apply.example/field?c%6Flor=blue", "https://apply.example/field?c%6Flor=blue"},
		{"https://apply.example/field?color=%2572ef", "https://apply.example/field?color=%2572ef"},
		{"https://apply.example/field?%zz=1&color=blue", "https://apply.example/field?color=blue"},
		{"https://apply.example/field?%52%45%46=secret&plan=pro", "https://apply.example/field?plan=pro"},
		{"https://apply.example/field?color=blue&%72ef=a&%72ef=b&color=green", "https://apply.example/field?color=blue&color=green"},
		{"https://apply.example/field?ReF=a&ReF=b#notes", "https://apply.example/field#notes"},
		{"https://apply.example/field?refresh=1&preference=keep", "https://apply.example/field?refresh=1&preference=keep"},
		{"https://apply.example/field?utm=keep&utm_source=drop", "https://apply.example/field?utm=keep"},
		{"https://apply.example/field?ref=1", "https://apply.example/field"},
		{"http://user:pass@apply.example/field?color=blue", ""},
		{"javascript:alert(1)?ref=1", ""},
		{"ftp://apply.example/field?color=blue", ""},
		{"not a url", ""},
		{"", ""},
	}
	for _, tc := range encoded {
		if got := publicApplyURL(tc.raw); got != tc.want {
			t.Fatalf("%s -> %q, want %q", tc.raw, got, tc.want)
		}
	}
	five := nestPercent(encodeQueryBytes("color"), 4)
	if got := publicApplyURL("https://apply.example/field?" + five + "=blue"); got != "https://apply.example/field?"+five+"=blue" {
		t.Fatalf("five-deep benign key changed: %s", got)
	}
	six := nestPercent(encodeQueryBytes("color"), 5)
	if got := publicApplyURL("https://apply.example/field?" + six + "=blue&plan=pro"); got != "https://apply.example/field?plan=pro" {
		t.Fatalf("six-deep benign key stayed: %s", got)
	}
}

func TestReferralCodeQueryIsDropped(t *testing.T) {
	cases := []struct{ raw, want string }{
		{"https://apply.example/field?referralCode=x", "https://apply.example/field"},
		{"https://apply.example/field?referralcode=x", "https://apply.example/field"},
		{"https://apply.example/field?REFERRALCODE=x", "https://apply.example/field"},
		{"https://apply.example/field?ReFeRrAlCoDe=x", "https://apply.example/field"},
		{"https://apply.example/field?plan=pro&referralCode=x", "https://apply.example/field?plan=pro"},
		{"https://apply.example/field?referralCode=x&plan=pro", "https://apply.example/field?plan=pro"},
		{"https://apply.example/field?plan=pro", "https://apply.example/field?plan=pro"},
		{"https://apply.example/field", "https://apply.example/field"},
	}
	for _, tc := range cases {
		if got := publicApplyURL(tc.raw); got != tc.want {
			t.Fatalf("%s -> %q, want %q", tc.raw, got, tc.want)
		}
	}
	card := listingFields(database.MarketplaceOffer{ApplyURL: "https://apply.example/field?referralCode=x&plan=pro"})
	if card["apply_url"] != "https://apply.example/field?plan=pro" {
		t.Fatalf("offer card apply_url = %#v", card["apply_url"])
	}
}

func encodeQueryBytes(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		b.WriteByte('%')
		b.WriteString(strings.ToUpper(hex.EncodeToString([]byte{s[i]})))
	}
	return b.String()
}

func nestPercent(s string, rounds int) string {
	for i := 0; i < rounds; i++ {
		s = strings.ReplaceAll(s, "%", "%25")
	}
	return s
}

func TestPublicApplyURLProperty(t *testing.T) {
	rng := rand.New(rand.NewSource(159))
	tracking := []string{"ref", "via", "aff", "affiliate", "aff_id", "affid", "partner", "referral", "referrer", "utm_source", "utm_medium", "utm_campaign", "UTM_Term"}
	safe := []string{"color", "plan", "sku", "lang", "refresh", "preference", "utm"}
	for i := 0; i < 80; i++ {
		var parts []string
		want := map[string][]string{}
		n := 1 + rng.Intn(8)
		for j := 0; j < n; j++ {
			if rng.Intn(2) == 0 {
				key := tracking[rng.Intn(len(tracking))]
				if rng.Intn(4) == 0 && strings.EqualFold(key, "ref") {
					parts = append(parts, "%72ef="+randToken(rng))
					continue
				}
				if rng.Intn(2) == 0 {
					key = strings.ToUpper(key)
				}
				encoded := url.QueryEscape(key)
				depth := rng.Intn(6)
				for d := 0; d < depth; d++ {
					encoded = encodeQueryBytes(encoded)
				}
				parts = append(parts, encoded+"="+randToken(rng))
				continue
			}
			key := safe[rng.Intn(len(safe))]
			value := randToken(rng)
			parts = append(parts, url.QueryEscape(key)+"="+url.QueryEscape(value))
			want[key] = append(want[key], value)
		}
		fragment := []string{"", "notes", "apply"}[rng.Intn(3)]
		raw := "https://apply.example/field?" + strings.Join(parts, "&")
		if fragment != "" {
			raw += "#" + fragment
		}
		got := publicApplyURL(raw)
		parsed, err := url.Parse(got)
		if err != nil || parsed.Scheme != "https" || parsed.Host != "apply.example" {
			t.Fatalf("input %s output %s err %v", raw, got, err)
		}
		if parsed.Fragment != fragment {
			t.Fatalf("fragment %q became %q from %s", fragment, parsed.Fragment, raw)
		}
		gotValues := map[string][]string{}
		if parsed.RawQuery != "" {
			for _, part := range strings.Split(parsed.RawQuery, "&") {
				key := part
				value := ""
				if cut := strings.IndexByte(part, '='); cut >= 0 {
					key, value = part[:cut], part[cut+1:]
				}
				decodedKey, ok := stableQueryUnescape(key)
				if !ok || trackingQueryKey(decodedKey) {
					t.Fatalf("tracking key %q survived in %s from %s", key, got, raw)
				}
				decodedValue, err := url.QueryUnescape(value)
				if err != nil {
					t.Fatal(err)
				}
				gotValues[decodedKey] = append(gotValues[decodedKey], decodedValue)
			}
		}
		for key, values := range want {
			if strings.Join(gotValues[key], ",") != strings.Join(values, ",") {
				t.Fatalf("key %s values %v, want %v, output %s", key, gotValues[key], values, got)
			}
		}
	}
}

func TestPreviewApplyURLDropsStoredRef(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	makerID := insertPublisherMaker(t, db)
	insertTrustOffer(t, db, makerID, "Field Notes", "joined", "https://apply.example/field?ref=leak-me&color=blue", "https://secret.example/ref/do-not-leak")
	page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head><title>Notes</title><meta property="og:type" content="article"></head><body><article><p>A pocket notebook for daily pages.</p></article></body></html>`))
	}))
	t.Cleanup(page.Close)
	h := &PreviewHandler{DB: db, Limiter: NewIPRateLimiter(10, time.Minute), Fetch: pinnedPreviewFetcher(page, true)}
	rec := postPreview(t, newPreviewRouter(h), `{"url":"https://www.victormotricala.it/ai/post"}`, "203.0.113.70:1")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "ref=") || strings.Contains(body, "referral_link") || strings.Contains(body, "leak-me") || strings.Contains(body, "secret.example") {
		t.Fatalf("body leaked a tracking value: %s", body)
	}
	if !strings.Contains(body, `"apply_url":"https://apply.example/field?color=blue"`) {
		t.Fatalf("apply_url = %s", body)
	}
}

func TestVictorPropertyOnlyOwnHosts(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 20; i++ {
		path := "/" + randToken(rng)
		if !victorProperty("https://www.victormotricala.it"+path) || !victorProperty("https://victormotricala.it"+path) {
			t.Fatalf("own site %s", path)
		}
		status := "https://x.com/VictorMotricala/status/" + randToken(rng)
		if !victorProperty(status) || !victorProperty("https://mobile.twitter.com/victormotricala") {
			t.Fatal(status)
		}
		other := "https://x.com/" + randToken(rng) + "/status/1"
		if victorProperty(other) || victorProperty("https://"+randToken(rng)+".example/ai/post") || victorProperty("https://victormotricala.it.example/ai") {
			t.Fatal(other)
		}
	}
}

func TestOfferCursorAndLimitProperties(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rng := rand.New(rand.NewSource(156))
	trusts := []string{"verified", "joined", "unverified", "other"}
	filters := []string{"", "verified", "joined", "unverified"}
	queries := []string{"", "notes", "catalog"}
	for i := 0; i < 40; i++ {
		filter := filters[rng.Intn(len(filters))]
		q := queries[rng.Intn(len(queries))]
		var checked *time.Time
		if rng.Intn(2) == 0 {
			tm := time.Date(2020+rng.Intn(6), time.Month(1+rng.Intn(12)), 1+rng.Intn(28), 12, 0, 0, 0, time.FixedZone("CET", 3600))
			checked = &tm
		}
		offer := database.MarketplaceOffer{
			OfferID:      randomOfferID(rng),
			ListingTrust: trusts[rng.Intn(len(trusts))],
			LastChecked:  checked,
			SourceURL:    []string{"", "https://programs.example/terms"}[rng.Intn(2)],
		}
		filters := database.PublicOfferFilters{Query: q, Trust: filter}
		cursor := encodeOfferCursor(filters, offer)
		got, code := decodeOfferCursor(cursor, filters)
		if code != "" || got == nil || got.ID != offer.OfferID || got.Rank != offer.ShelfRank() || got.Date != listingDate(checked) {
			t.Fatalf("round trip %+v code %s got %+v", offer, code, got)
		}
		if _, code = decodeOfferCursor(cursor, database.PublicOfferFilters{Query: q + "x", Trust: filter}); code != "cursor_filter" {
			t.Fatalf("q mismatch %s", code)
		}
		if _, code = decodeOfferCursor(cursor, database.PublicOfferFilters{Query: q, Trust: filter + "x"}); code != "cursor_filter" {
			t.Fatalf("trust mismatch %s", code)
		}
	}
	for _, raw := range []string{"%%%", "not-base64", "eyJ2Ijo5fQ"} {
		if _, code := decodeOfferCursor(raw, database.PublicOfferFilters{}); code != "cursor_invalid" {
			t.Fatalf("%s -> %s", raw, code)
		}
	}
	for i := 0; i < 30; i++ {
		n := rng.Intn(140) - 10
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/v1/offers?limit="+strconv.Itoa(n), nil)
		got, ok := offerPageLimit(c)
		if n >= 1 && n <= 100 {
			if !ok || got != n {
				t.Fatalf("limit %d -> %d ok %v", n, got, ok)
			}
			continue
		}
		if ok || w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "limit_invalid") {
			t.Fatalf("limit %d accepted as %d %d %s", n, got, w.Code, w.Body.String())
		}
	}
}

func TestListingTrustSortProperty(t *testing.T) {
	rng := rand.New(rand.NewSource(1562))
	labels := []string{"verified", "joined", "unverified", "weird"}
	categories := []string{"", "ai-video", "web3", "design"}
	quotes := []string{"", "Earn 20% of the first payment.", "terms on application", "Terms On Application"}
	for trial := 0; trial < 30; trial++ {
		n := 1 + rng.Intn(10)
		offers := make([]database.MarketplaceOffer, n)
		scores := make([]int, n)
		order := make([]int, n)
		for i := 0; i < n; i++ {
			order[i] = i
			offers[i].ListingTrust = labels[rng.Intn(len(labels))]
			offers[i].Category = categories[rng.Intn(len(categories))]
			offers[i].CommissionText = quotes[rng.Intn(len(quotes))]
			scores[i] = rng.Intn(50)
			if rng.Intn(3) > 0 {
				tm := time.Date(2024, time.January, 1+rng.Intn(27), 0, 0, 0, 0, time.UTC)
				offers[i].LastChecked = &tm
			}
		}
		got := sortByListingTrust(offers, order, scores)
		for i := 1; i < len(got); i++ {
			prev, next := offers[got[i-1]], offers[got[i]]
			if catalogBefore(next, prev, scores[got[i]], scores[got[i-1]]) {
				t.Fatal("order moved backward")
			}
		}
	}
}

// catalogBefore is the sort spec: trust, then category, then quoted terms
// before "terms on application", then last_checked descending, then relevance.
func catalogBefore(a, b database.MarketplaceOffer, scoreA, scoreB int) bool {
	if ra, rb := trustRank(a.ListingTrust), trustRank(b.ListingTrust); ra != rb {
		return ra < rb
	}
	if a.Category != b.Category {
		return a.Category < b.Category
	}
	if ta, tb := termsRank(a.CommissionText), termsRank(b.CommissionText); ta != tb {
		return ta < tb
	}
	aHas, aAt := checkedAt(a.LastChecked)
	bHas, bAt := checkedAt(b.LastChecked)
	if aHas != bHas {
		return aHas
	}
	if aHas && !aAt.Equal(bAt) {
		return aAt.After(bAt)
	}
	return scoreA > scoreB
}

func randToken(rng *rand.Rand) string {
	const alphabet = "abcdefghijklmnopqstuvwxyz0123456789"
	b := make([]byte, 4+rng.Intn(4))
	for i := range b {
		b[i] = alphabet[rng.Intn(len(alphabet))]
	}
	return string(b)
}

func randomOfferID(rng *rand.Rand) string {
	hex := "0123456789abcdef"
	var b strings.Builder
	for i := 0; i < 36; i++ {
		switch i {
		case 8, 13, 18, 23:
			b.WriteByte('-')
		default:
			b.WriteByte(hex[rng.Intn(len(hex))])
		}
	}
	return b.String()
}
