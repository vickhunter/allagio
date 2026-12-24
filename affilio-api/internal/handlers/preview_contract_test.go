package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/preview"

	"github.com/gin-gonic/gin"
)

func TestPreviewContractChannelsAndErrors(t *testing.T) {
	ginMode(t)
	htmlPage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/ai/connettori-plugin-claude":
			_, _ = io.WriteString(w, `<html><head><title>Connectors</title><meta property="og:type" content="article"><meta name="author" content="Ada"><meta property="og:image" content="https://cdn.example/cover.jpg"></head><body><article><p>A public note about connectors and plugins.</p></article></body></html>`)
		case "/":
			_, _ = io.WriteString(w, `<html><head><title>Home</title></head><body><main><p>Welcome to the public site.</p></main></body></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(htmlPage.Close)
	html := &PreviewHandler{Limiter: NewIPRateLimiter(30, time.Minute), Fetch: pinnedPreviewFetcher(htmlPage, false)}
	htmlRouter := newPreviewRouter(html)

	blog := postPreview(t, htmlRouter, `{"url":"http://preview.example/ai/connettori-plugin-claude"}`, "203.0.113.50:1")
	assertPreviewPage(t, blog, "blog", "Ada", "https://cdn.example/cover.jpg", "http://preview.example/ai/connettori-plugin-claude")
	generic := postPreview(t, htmlRouter, `{"url":"http://preview.example/"}`, "203.0.113.50:2")
	assertPreviewPage(t, generic, "generic", "", "", "http://preview.example/")

	fixture := readPreviewFixture(t)
	if strings.Contains(string(fixture), "referral_link") {
		t.Fatal("fixture contains referral_link")
	}
	tlsPage := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "publish.twitter.com":
			http.Redirect(w, r, "https://publish.x.com/oembed?"+r.URL.RawQuery, http.StatusMovedPermanently)
		case "publish.x.com":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(fixture)
		case "www.youtube.com":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"title":"A public clip","author_name":"Ada","thumbnail_url":"https://i.ytimg.com/vi/abc/hqdefault.jpg","html":"<iframe></iframe>"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(tlsPage.Close)
	social := &PreviewHandler{Limiter: NewIPRateLimiter(30, time.Minute), Fetch: pinnedPreviewFetcher(tlsPage, true)}
	socialRouter := newPreviewRouter(social)
	xpost := postPreview(t, socialRouter, `{"url":"https://x.com/jack/status/20"}`, "203.0.113.50:3")
	assertPreviewPage(t, xpost, "x", "jack", "https://pbs.twimg.com/media/example.jpg", "https://x.com/jack/status/20")
	video := postPreview(t, socialRouter, `{"url":"https://youtu.be/abc"}`, "203.0.113.50:4")
	assertPreviewPage(t, video, "youtube", "Ada", "https://i.ytimg.com/vi/abc/hqdefault.jpg", "https://youtu.be/abc")

	blockedDial := preview.Fetcher{
		LookupIP: func(context.Context, string) ([]net.IP, error) {
			t.Fatal("a rejected url was resolved")
			return nil, io.ErrUnexpectedEOF
		},
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("a rejected url was dialed")
			return nil, io.ErrUnexpectedEOF
		},
	}
	guard := &PreviewHandler{Limiter: NewIPRateLimiter(30, time.Minute), Fetch: blockedDial}
	guardRouter := newPreviewRouter(guard)
	probes := []struct {
		body    string
		status  int
		code    string
		channel string
	}{
		{`{"url":"http://127.0.0.1/"}`, http.StatusBadRequest, "blocked_url", ""},
		{`{"url":"http://169.254.169.254/latest/meta-data"}`, http.StatusBadRequest, "blocked_url", ""},
		{`{"url":"http://[::1]/"}`, http.StatusBadRequest, "blocked_url", ""},
		{`{"url":"file:///etc/passwd"}`, http.StatusBadRequest, "invalid_url", ""},
		{`{"url":"gopher://example.com/"}`, http.StatusBadRequest, "invalid_url", ""},
		{`{"url":"https://www.instagram.com/p/abc"}`, http.StatusUnprocessableEntity, "channel_unsupported", "instagram"},
		{`{"url":"https://m.instagram.com/reel/abc"}`, http.StatusUnprocessableEntity, "channel_unsupported", "instagram"},
		{`{"url":"https://www.linkedin.com/posts/abc"}`, http.StatusUnprocessableEntity, "channel_unsupported", "linkedin"},
		{`{"url":"https://lnkd.in/abc"}`, http.StatusUnprocessableEntity, "channel_unsupported", "linkedin"},
		{`{"url":"https://pin.it/abc"}`, http.StatusUnprocessableEntity, "channel_unsupported", "pinterest"},
		{`{"url":"https://www.pinterest.com/pin/1"}`, http.StatusUnprocessableEntity, "channel_unsupported", "pinterest"},
		{`{"url":"https://vm.tiktok.com/abc"}`, http.StatusUnprocessableEntity, "channel_unsupported", "tiktok"},
		{`{"url":"https://www.tiktok.com/@a/video/1"}`, http.StatusUnprocessableEntity, "channel_unsupported", "tiktok"},
	}
	for _, tc := range probes {
		rec := postPreview(t, guardRouter, tc.body, "203.0.113.50:9")
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		errText, _ := body["error"].(string)
		channel, _ := body["channel"].(string)
		if rec.Code != tc.status || body["code"] != tc.code || errText == "" || channel != tc.channel {
			t.Fatalf("%s: %d %s", tc.body, rec.Code, rec.Body.String())
		}
		if tc.channel == "" && len(body) != 2 {
			t.Fatalf("%s shape %v", tc.body, body)
		}
	}
}

func TestPreviewOfferStaysOnVictorJoinedListings(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ginMode(t)
	makerID := insertPublisherMaker(t, db)
	insertTrustOffer(t, db, makerID, "Verified Kit", "verified", "", "")
	insertTrustOffer(t, db, makerID, "Public Notes", "unverified", "https://apply.example/public", "")
	joinedID := insertTrustOffer(t, db, makerID, "Field Notes", "joined", "https://apply.example/field", "https://secret.example/ref/do-not-leak")
	insertTrustOffer(t, db, makerID, "Official Partner", "joined", "https://apply.example/skip", "")

	page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Host == "publish.twitter.com":
			http.Redirect(w, r, "https://publish.x.com/oembed?"+r.URL.RawQuery, http.StatusMovedPermanently)
		case r.Host == "publish.x.com":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"title":"A notebook","author_name":"Ada","html":"<blockquote><p>A pocket notebook for daily pages.</p></blockquote>"}`)
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<html><head><title>Notes</title><meta property="og:type" content="article"></head><body><article><p>A pocket notebook for daily pages.</p></article></body></html>`)
		}
	}))
	t.Cleanup(page.Close)
	h := &PreviewHandler{DB: db, Limiter: NewIPRateLimiter(20, time.Minute), Fetch: pinnedPreviewFetcher(page, true)}
	r := newPreviewRouter(h)
	for _, raw := range []string{
		`{"url":"https://x.com/VictorMotricala/status/2122427873642332320"}`,
		`{"url":"https://twitter.com/VictorMotricala"}`,
	} {
		rec := postPreview(t, r, raw, "203.0.113.60:1")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", raw, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "referral_link") || strings.Contains(rec.Body.String(), "do-not-leak") || strings.Contains(rec.Body.String(), "secret.example") {
			t.Fatalf("%s leaked a private link: %s", raw, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		offer, _ := body["offer"].(map[string]any)
		if offer == nil || offer["id"] != joinedID || offer["listing_trust"] != "joined" || offer["apply_url"] != "https://apply.example/field" {
			t.Fatalf("%s offer = %#v", raw, body["offer"])
		}
		if _, ok := offer["referral_link"]; ok {
			t.Fatalf("%s offer has referral_link", raw)
		}
		name, _ := offer["name"].(string)
		blurb, _ := offer["blurb"].(string)
		if previewCopyBanned.MatchString(name) || previewCopyBanned.MatchString(blurb) {
			t.Fatalf("%s copy %q %q", raw, name, blurb)
		}
	}
	mapped := postPreview(t, r, `{"url":"https://www.victormotricala.it/ai/connettori-plugin-claude"}`, "203.0.113.60:3")
	if mapped.Code != http.StatusOK {
		t.Fatalf("mapped: %d %s", mapped.Code, mapped.Body.String())
	}
	var mappedBody map[string]any
	if err := json.Unmarshal(mapped.Body.Bytes(), &mappedBody); err != nil {
		t.Fatal(err)
	}
	if mappedBody["offer"] != nil {
		t.Fatalf("unjoined curated post fell through to another offer: %s", mapped.Body.String())
	}
	other := postPreview(t, r, `{"url":"https://example.com/ai/someone-else"}`, "203.0.113.60:2")
	if other.Code != http.StatusOK {
		t.Fatalf("third party: %d %s", other.Code, other.Body.String())
	}
	var otherBody map[string]any
	if err := json.Unmarshal(other.Body.Bytes(), &otherBody); err != nil {
		t.Fatal(err)
	}
	if otherBody["offer"] != nil || strings.Contains(other.Body.String(), "referral_link") {
		t.Fatalf("third party offer = %s", other.Body.String())
	}
}

func TestPreviewOfferCardEmptyTaglineLeavesBlurbEmpty(t *testing.T) {
	card := previewOfferCard(database.MarketplaceOffer{
		OfferID:        "offer-empty-tagline",
		ProductName:    "Field Notes",
		ProductTagline: "",
		ListingTrust:   "joined",
		ApplyURL:       "https://apply.example/field",
	})
	if card == nil {
		t.Fatal("empty tagline dropped a joined offer")
	}
	if card.Blurb == "A program that fits this page." {
		t.Fatalf("empty tagline used the old English fallback %q", card.Blurb)
	}
	if card.Blurb != "" {
		t.Fatalf("empty tagline produced server copy %q", card.Blurb)
	}
	if card.ID != "offer-empty-tagline" || card.Name != "Field Notes" || card.ListingTrust != "joined" || card.ApplyURL != "https://apply.example/field" {
		t.Fatalf("offer card changed another field: %#v", card)
	}
}

func assertPreviewPage(t *testing.T, rec *httptest.ResponseRecorder, channel, author, image, rawURL string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", channel, rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "referral_link") {
		t.Fatalf("%s leaked referral_link: %s", channel, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["channel"] != channel || body["author"] != author || body["image_url"] != image || body["image"] != image || body["url"] != rawURL || body["demo"] != true || body["offer"] != nil {
		t.Fatalf("%s body = %s", channel, rec.Body.String())
	}
	if _, ok := body["text"].(string); !ok {
		t.Fatalf("%s text = %#v", channel, body["text"])
	}
	if _, ok := body["title"].(string); !ok {
		t.Fatalf("%s title = %#v", channel, body["title"])
	}
}

func insertTrustOffer(t *testing.T, db *database.DB, makerID, name, trust, applyURL, referral string) string {
	t.Helper()
	tagline := "A different tool."
	keywords := []string{"quilt"}
	if name == "Field Notes" {
		tagline = "A pocket notebook for daily pages."
		keywords = []string{"notebook", "pages"}
	}
	var productID, offerID string
	if err := db.Pool.QueryRow(context.Background(), `INSERT INTO products(maker_id, name, website_url, product_type, keywords, tagline, primary_category)
VALUES ($1,$2,'https://notes.example','saas',$3,$4,'notes') RETURNING id`, makerID, name, keywords, tagline).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	var checked any
	source := ""
	if trust != "verified" {
		checked = "2026-01-15"
		source = "https://source.example/program"
	}
	if err := db.Pool.QueryRow(context.Background(), `INSERT INTO offers(product_id, status, commission_type, commission_value, commission_currency, landing_url, listing_trust, last_checked, source_url, apply_url, referral_link)
VALUES ($1,'listed','percentage',10,'USD','https://notes.example',$2,$3,$4,$5,$6) RETURNING id`, productID, trust, checked, source, applyURL, referral).Scan(&offerID); err != nil {
		t.Fatal(err)
	}
	return offerID
}

func ginMode(t *testing.T) {
	t.Helper()
	gin.SetMode(gin.TestMode)
}
