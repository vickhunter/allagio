package seedcatalog

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestExpansionFixtureIsExamples(t *testing.T) {
	programs, rejected, err := ParseExpansionFile("testdata/expansion.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if len(rejected) != 0 {
		t.Fatalf("fixture rejected %#v", rejected)
	}
	if len(programs) < 3 || len(programs) > 5 {
		t.Fatalf("fixture has %d rows, want 3 to 5 examples", len(programs))
	}
	for _, p := range programs {
		if !strings.HasPrefix(p.ID, "example-") || !strings.Contains(p.PayoutQuote, "Example only") {
			t.Fatalf("fixture row is not marked as an example: %#v", p)
		}
		if TrackingApplyURL(p.ApplyURL) {
			t.Fatalf("fixture stores a referral link: %s", p.ApplyURL)
		}
	}
}

func TestExpansionRejectsMissingSourceOrQuote(t *testing.T) {
	raw := strings.Join([]string{
		`{"id":"example-no-source","programma":"Example","vendor":"Example","brand_domain":"nosource.example","category":"ai-video","source_url":"","commission_quote":"Example only: 10%.","last_checked":"2026-12-01","apply_url":"https://nosource.example/affiliates"}`,
		`{"id":"example-no-quote","programma":"Example","vendor":"Example","brand_domain":"noquote.example","category":"ai-video","source_url":"https://noquote.example/affiliates","commission_quote":"","last_checked":"2026-12-01","apply_url":"https://noquote.example/affiliates"}`,
	}, "\n")
	programs, rejected, err := ParseExpansion(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(programs) != 0 {
		t.Fatalf("stored %#v", programs)
	}
	got := map[string]string{}
	for _, action := range rejected {
		got[action.ID] = action.Detail
	}
	if got["example-no-source"] != "no_source_url" || got["example-no-quote"] != "no_commission_quote" {
		t.Fatalf("rejected %#v", rejected)
	}
}

func TestExpansionRejectsReferralApplyURL(t *testing.T) {
	for _, raw := range []string{
		`{"id":"example-ref","programma":"Example","vendor":"Example","brand_domain":"ref.example","category":"ai-video","source_url":"https://ref.example/affiliates","commission_quote":"Example only: 10%.","last_checked":"2026-12-01","apply_url":"https://ref.example/affiliates?ref=abc"}`,
		`{"id":"example-utm","programma":"Example","vendor":"Example","brand_domain":"utm.example","category":"ai-video","source_url":"https://utm.example/affiliates","commission_quote":"Example only: 10%.","last_checked":"2026-12-01","apply_url":"https://utm.example/affiliates?utm_source=newsletter"}`,
		`{"id":"example-aff","programma":"Example","vendor":"Example","brand_domain":"aff.example","category":"ai-video","source_url":"https://aff.example/affiliates","commission_quote":"Example only: 10%.","last_checked":"2026-12-01","apply_url":"https://aff.example/affiliates?aff=1"}`,
		`{"id":"example-via","programma":"Example","vendor":"Example","brand_domain":"via.example","category":"ai-video","source_url":"https://via.example/affiliates","commission_quote":"Example only: 10%.","last_checked":"2026-12-01","apply_url":"https://via.example/affiliates?via=partner"}`,
	} {
		programs, rejected, err := ParseExpansion(strings.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if len(programs) != 0 || len(rejected) != 1 || rejected[0].Detail != "referral_link" {
			t.Fatalf("raw %s programs %#v rejected %#v", raw, programs, rejected)
		}
	}
	reclaim := "https://reclaim.ai/affiliate-program?gsxid=k5cfafOtWVRcL6&gspk=Y2hyaXNtYXR0aGV3"
	if !TrackingApplyURL(reclaim) {
		t.Fatal("Reclaim GrowSurf URL was accepted")
	}
	if TrackingApplyURL("https://reclaim.ai/affiliate-program") {
		t.Fatal("clean Reclaim URL was rejected")
	}
	if TrackingApplyURL("https://www.totalav.com/affiliate?forceLang=nl") {
		t.Fatal("forceLang was treated as a referral")
	}
	sourceOnly := `{"id":"reclaim-affiliate","programma":"Reclaim","vendor":"Reclaim","brand_domain":"reclaim.ai","category":"productivity-notes","source_url":"` + reclaim + `","commission_quote":"Example only: 25%.","last_checked":"2026-12-11","apply_url":"https://reclaim.ai/affiliate-program"}`
	programs, rejected, err := ParseExpansion(strings.NewReader(sourceOnly))
	if err != nil {
		t.Fatal(err)
	}
	if len(programs) != 0 || len(rejected) != 1 || rejected[0].Detail != "referral_link" {
		t.Fatalf("source url programs %#v rejected %#v", programs, rejected)
	}
	clean := `{"id":"example-clean","programma":"Example","vendor":"Example","brand_domain":"clean.example","category":"ai-video","source_url":"https://clean.example/affiliates","commission_quote":"Example only: 10%.","last_checked":"2026-12-01","apply_url":"https://clean.example/affiliates"}`
	programs, rejected, err = ParseExpansion(strings.NewReader(clean))
	if err != nil {
		t.Fatal(err)
	}
	if len(rejected) != 0 || len(programs) != 1 || programs[0].ApplyURL != "https://clean.example/affiliates" {
		t.Fatalf("clean programs %#v rejected %#v", programs, rejected)
	}
}

func TestCategoryMapUsesTaxonomy(t *testing.T) {
	path := findRepoFile(t, "catalog/category-map.json")
	categories, err := LoadCategoryMap(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(categories) != 252 {
		t.Fatalf("category map has %d ids, want 252", len(categories))
	}
	accepted := map[string]string{
		"pawns-affiliate":    "vpn-security",
		"crescion-affiliate": "ai-agents-automation",
		"weav-affiliate":     "ai-agents-automation",
		"mira-affiliate":     "ai-agents-automation",
		"twin-affiliate":     "ai-agents-automation",
		"okara-affiliate":    "ai-agents-automation",
	}
	for id, slug := range accepted {
		if categories[id] != slug {
			t.Fatalf("%s maps to %q, want %s", id, categories[id], slug)
		}
	}
}

func TestCatalogExpansionParses(t *testing.T) {
	programs, rejected, err := ParseExpansionFile(findRepoFile(t, "catalog/expansion.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rejected) != 0 {
		t.Fatalf("expansion rejected %#v", rejected[:min(3, len(rejected))])
	}
	if len(programs) != 273 {
		t.Fatalf("expansion has %d rows, want 273", len(programs))
	}
	var reclaim Program
	for _, p := range programs {
		if p.ID == "reclaim-affiliate" {
			reclaim = p
		}
	}
	if reclaim.ApplyURL != "https://reclaim.ai/affiliate-program" || strings.Contains(reclaim.Fonte, "gsxid") || strings.Contains(reclaim.Fonte, "gspk") {
		t.Fatalf("reclaim still carries a referral query: %#v", reclaim)
	}
}

func TestExportWhyFile(t *testing.T) {
	notes, err := LoadExportWhy(findRepoFile(t, "catalog/export-why.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) == 0 {
		t.Fatal("export why is empty")
	}
	note, ok := notes["opusclip-affiliate"]
	if !ok || note.Why == "" || note.URL == "" {
		t.Fatalf("opusclip why %#v", note)
	}
	programs := []Program{{ID: "opusclip-affiliate"}, {ID: "other", Why: "kept", WhyURL: "https://kept.example"}}
	AttachExportWhy(programs, notes)
	if programs[0].Why == "" || programs[0].WhyURL == "" {
		t.Fatal("export why was not attached")
	}
	if programs[1].Why != "kept" {
		t.Fatal("existing why was replaced")
	}
}

func TestCoverageGateFixture(t *testing.T) {
	quoted, total, err := LoadCoverageFixture("testdata/coverage-full.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := CoverageGate(quoted, total); err != nil {
		t.Fatal(err)
	}
	quoted, total, err = LoadCoverageFixture("testdata/coverage-short.json")
	if err != nil {
		t.Fatal(err)
	}
	err = CoverageGate(quoted, total)
	if err == nil || !errors.Is(err, ErrCoverageShort) {
		t.Fatalf("short fixture err %v", err)
	}
	if !strings.Contains(err.Error(), "web3 quoted=14") || !strings.Contains(err.Error(), "design total=19") {
		t.Fatalf("short fixture did not name both misses: %v", err)
	}
}

func findRepoFile(t *testing.T, rel string) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		path := dir + "/" + rel
		if _, err := os.Stat(path); err == nil {
			return path
		}
		parent := dir[:strings.LastIndex(dir, "/")]
		if parent == dir || parent == "" {
			t.Fatalf("missing %s", rel)
		}
		dir = parent
	}
}
