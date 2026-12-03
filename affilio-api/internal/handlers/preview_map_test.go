package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCanonicalPostKeyIgnoresHostAliasSlashAndQuery(t *testing.T) {
	want := "https://x.com/victormotricala/status/2120200364754432397"
	for _, raw := range []string{
		"https://x.com/VictorMotricala/status/2120200364754432397",
		"https://twitter.com/VictorMotricala/status/2120200364754432397/",
		"https://www.twitter.com/VictorMotricala/status/2120200364754432397?s=20",
		"http://x.com/VictorMotricala/status/2120200364754432397#top",
	} {
		if got := canonicalPostKey(raw); got != want {
			t.Fatalf("%s -> %s", raw, got)
		}
	}
	blog := "https://victormotricala.it/ai/mcp-server"
	if got := canonicalPostKey("https://www.victormotricala.it/ai/mcp-server/?utm_source=x"); got != blog {
		t.Fatalf("blog key = %s", got)
	}
}

func TestFeedPasteOfferMatchesDefaultOffer(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ginMode(t)
	makerID := insertPublisherMaker(t, db)
	insertTrustOffer(t, db, makerID, "Field Notes", "joined", "https://programs.test/notes", "")
	ids := map[string]string{
		"brevo":      insertTrustOffer(t, db, makerID, "Brevo", "joined", "https://programs.test/brevo?ref=drop&plan=public", ""),
		"later":      insertTrustOffer(t, db, makerID, "Later", "joined", "https://programs.test/later", ""),
		"leadpages":  insertTrustOffer(t, db, makerID, "Leadpages", "joined", "https://programs.test/leadpages", ""),
		"instapage":  insertTrustOffer(t, db, makerID, "Instapage", "joined", "https://programs.test/instapage", ""),
		"elevenlabs": insertTrustOffer(t, db, makerID, "ElevenLabs", "joined", "https://programs.test/eleven", "https://secret.example/ref/do-not-leak"),
	}

	page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "publish.twitter.com":
			http.Redirect(w, r, "https://publish.x.com/oembed?"+r.URL.RawQuery, http.StatusMovedPermanently)
		case "publish.x.com":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"title":"A public walk","author_name":"Ada","html":"<blockquote><p>The tram was delayed and the rain was warm.</p></blockquote>"}`)
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<html><head><title>A public walk</title><meta property="og:type" content="article"></head><body><article><p>The tram was delayed and the rain was warm.</p></article></body></html>`)
		}
	}))
	t.Cleanup(page.Close)
	h := &PreviewHandler{DB: db, Limiter: NewIPRateLimiter(30, time.Minute), Fetch: pinnedPreviewFetcher(page, true)}
	router := newPreviewRouter(h)
	router.GET("/api/preview/default-offers", h.DefaultOffers)

	feedReq := httptest.NewRequest(http.MethodGet, "/api/preview/default-offers", nil)
	feedRec := httptest.NewRecorder()
	router.ServeHTTP(feedRec, feedReq)
	if feedRec.Code != http.StatusOK {
		t.Fatalf("feed %d %s", feedRec.Code, feedRec.Body.String())
	}
	var feed struct {
		Offers []struct {
			Key      string `json:"key"`
			ID       string `json:"id"`
			Name     string `json:"name"`
			ApplyURL string `json:"apply_url"`
		} `json:"offers"`
		Pairings []struct {
			URL string `json:"url"`
			Key string `json:"key"`
		} `json:"pairings"`
	}
	if err := json.Unmarshal(feedRec.Body.Bytes(), &feed); err != nil {
		t.Fatal(err)
	}
	byKey := map[string]struct {
		ID       string
		Name     string
		ApplyURL string
	}{}
	for _, offer := range feed.Offers {
		byKey[offer.Key] = struct {
			ID       string
			Name     string
			ApplyURL string
		}{offer.ID, offer.Name, offer.ApplyURL}
	}
	if len(feed.Pairings) != len(curatedPosts) {
		t.Fatalf("pairings = %#v", feed.Pairings)
	}

	for i, post := range curatedPosts {
		rec := postPreview(t, router, `{"url":"`+post.URL+`"}`, "203.0.113.80:"+strconv.Itoa(i+1))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", post.URL, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "referral_link") || strings.Contains(rec.Body.String(), "do-not-leak") || strings.Contains(rec.Body.String(), "secret.example") || strings.Contains(rec.Body.String(), "ref=") {
			t.Fatalf("%s leaked %s", post.URL, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		offer, _ := body["offer"].(map[string]any)
		row := byKey[post.Key]
		if offer == nil || offer["id"] != row.ID || offer["id"] != ids[post.Key] || offer["name"] != row.Name || offer["apply_url"] != row.ApplyURL {
			t.Fatalf("%s paste %#v feed %#v", post.URL, offer, row)
		}
		if offer["name"] == "Field Notes" {
			t.Fatalf("%s used the fallback offer", post.URL)
		}
	}

	aliases := []struct {
		URL string
		Key string
	}{
		{URL: "https://twitter.com/VictorMotricala/status/2120200364754432397?s=20", Key: "elevenlabs"},
		{URL: "https://www.victormotricala.it/ai/mcp-server/?utm_source=x", Key: "instapage"},
	}
	for i, alias := range aliases {
		rec := postPreview(t, router, `{"url":"`+alias.URL+`"}`, "203.0.113.81:"+strconv.Itoa(i+1))
		if rec.Code != http.StatusOK {
			t.Fatalf("alias %s: %d %s", alias.URL, rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		offer, _ := body["offer"].(map[string]any)
		row := byKey[alias.Key]
		if offer == nil || offer["id"] != row.ID || offer["name"] != row.Name {
			t.Fatalf("alias %s paste %#v feed %#v", alias.URL, offer, row)
		}
	}

	unmatched := postPreview(t, router, `{"url":"https://www.victormotricala.it/ai/unpaired-walk"}`, "203.0.113.80:9")
	if unmatched.Code != http.StatusOK {
		t.Fatalf("unmatched %d %s", unmatched.Code, unmatched.Body.String())
	}
	var unmatchedBody map[string]any
	if err := json.Unmarshal(unmatched.Body.Bytes(), &unmatchedBody); err != nil {
		t.Fatal(err)
	}
	if unmatchedBody["offer"] != nil {
		t.Fatalf("unmatched offer = %s", unmatched.Body.String())
	}
}
