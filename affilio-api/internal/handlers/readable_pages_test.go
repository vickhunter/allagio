package handlers

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"affilio-api/internal/database"
)

func TestPublicAgentDocsNoFeesOrDeliveryIDs(t *testing.T) {
	r := mountBuiltLanding(t, "../../../affilio-wp/admin/build")
	deliveryID := regexp.MustCompile(`\bD-\d+`)
	for _, path := range []string{"/llms.txt", "/llms-full.txt", "/skill.md"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		body := rec.Body.String()
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		for _, line := range []string{
			"Allagio is free and open source and takes no fee on any deal; commissions shown are paid by the maker to the publisher.",
			"An agent token from POST /v1/agent-tokens lasts 24 hours.",
			"https://allagio.dev/orp/spec",
		} {
			if !strings.Contains(body, line) {
				t.Errorf("%s missing %q", path, line)
			}
		}
		if id := deliveryID.FindString(body); id != "" {
			t.Errorf("%s leaks internal delivery ID %q", path, id)
		}
	}
}

func TestReadableLandingHTMLAndCanonicalAssets(t *testing.T) {
	r := mountBuiltLanding(t, "../../../affilio-wp/admin/build")
	asset := regexp.MustCompile(`(?:src|href)="(/landing-assets/[^"]+\.(?:js|css))"`)
	for _, path := range []string{"/", "/makers", "/terms", "/marketplace"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		body := rec.Body.String()
		if rec.Code == http.StatusMovedPermanently {
			rec = httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"/", nil))
			body = rec.Body.String()
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		if strings.Contains(body, "landing-v9") || strings.Contains(body, "workers.dev") || !strings.Contains(body, `href="/orp/spec"`) {
			t.Errorf("%s still contains a legacy URL or does not link the spec", path)
		}
		if path == "/terms" && (!strings.Contains(body, "<noscript>") || !strings.Contains(body, "The operator is") || !strings.Contains(body, "Last updated")) {
			t.Error("/terms has no full legal fallback")
		}
		match := asset.FindStringSubmatch(body)
		if len(match) == 0 {
			t.Errorf("%s does not link a canonical landing asset", path)
			continue
		}
		canonical, legacy := httptest.NewRecorder(), httptest.NewRecorder()
		r.ServeHTTP(canonical, httptest.NewRequest(http.MethodGet, match[1], nil))
		r.ServeHTTP(legacy, httptest.NewRequest(http.MethodGet, strings.Replace(match[1], "/landing-assets/", "/landing-v9/", 1), nil))
		if canonical.Code != http.StatusOK || legacy.Code != http.StatusOK || canonical.Body.String() != legacy.Body.String() {
			t.Errorf("asset %s: canonical %d, alias %d", match[1], canonical.Code, legacy.Code)
		}
	}
}

func TestMarketListHTMLIncludesOfferCardText(t *testing.T) {
	body := marketListHTML([]database.MarketplaceOffer{{
		OfferID: "11111111-1111-1111-1111-111111111111", ProductName: "Northwind Desk",
		MakerName: "Lumen Works", ProductTagline: "A quiet desk",
		ListingTrust: "unverified", CommissionText: "20% of the first payment.",
	}}, "", "", "", "")
	for _, phrase := range []string{"Northwind Desk", "Lumen Works", "A quiet desk", "20% of the first payment."} {
		if !strings.Contains(body, phrase) {
			t.Errorf("HTML missing card text %q", phrase)
		}
	}
}
