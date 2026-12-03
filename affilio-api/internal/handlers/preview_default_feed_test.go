package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestDefaultOffersReadsJoinedApplyURL(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	ginMode(t)
	makerID := insertPublisherMaker(t, db)
	brevoID := insertTrustOffer(t, db, makerID, "Brevo Affiliate Program", "joined", "https://programs.test/brevo?ref=drop&plan=public", "")
	insertTrustOffer(t, db, makerID, "Later", "unverified", "https://programs.test/later", "")
	elevenID := insertTrustOffer(t, db, makerID, "ElevenLabs Creator Affiliate Program", "joined", "https://programs.test/eleven", "https://secret.example/ref/do-not-leak")
	insertTrustOffer(t, db, makerID, "Field Notes", "joined", "https://programs.test/notes", "")

	h := &PreviewHandler{DB: db}
	r := gin.New()
	r.GET("/api/preview/default-offers", h.DefaultOffers)
	req := httptest.NewRequest(http.MethodGet, "/api/preview/default-offers", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "referral_link") || strings.Contains(rec.Body.String(), "do-not-leak") || strings.Contains(rec.Body.String(), "secret.example") {
		t.Fatalf("leaked a private link: %s", rec.Body.String())
	}
	var body struct {
		Offers []struct {
			Key          string `json:"key"`
			ID           string `json:"id"`
			Name         string `json:"name"`
			ListingTrust string `json:"listing_trust"`
			ApplyURL     string `json:"apply_url"`
		} `json:"offers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	got := map[string]struct {
		ID       string
		Name     string
		ApplyURL string
	}{}
	for _, offer := range body.Offers {
		if offer.ListingTrust != "joined" {
			t.Fatalf("unjoined row %#v", offer)
		}
		got[offer.Key] = struct {
			ID       string
			Name     string
			ApplyURL string
		}{offer.ID, offer.Name, offer.ApplyURL}
	}
	brevo := got["brevo"]
	if brevo.ID != brevoID || brevo.Name != "Brevo Affiliate Program" || brevo.ApplyURL != "https://programs.test/brevo?plan=public" {
		t.Fatalf("brevo = %#v", brevo)
	}
	eleven := got["elevenlabs"]
	if eleven.ID != elevenID || eleven.ApplyURL != "https://programs.test/eleven" {
		t.Fatalf("elevenlabs = %#v", eleven)
	}
	for _, key := range []string{"later", "leadpages", "instapage"} {
		if _, ok := got[key]; ok {
			t.Fatalf("%s was returned", key)
		}
	}
}

func TestDefaultOffersWithoutDBIsEmpty(t *testing.T) {
	ginMode(t)
	h := &PreviewHandler{}
	r := gin.New()
	r.GET("/api/preview/default-offers", h.DefaultOffers)
	req := httptest.NewRequest(http.MethodGet, "/api/preview/default-offers", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty catalog %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Offers   []any `json:"offers"`
		Pairings []struct {
			URL string `json:"url"`
			Key string `json:"key"`
		} `json:"pairings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Offers) != 0 || len(body.Pairings) != len(curatedPosts) {
		t.Fatalf("empty catalog %s", rec.Body.String())
	}
}
