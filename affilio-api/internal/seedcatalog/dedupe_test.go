package seedcatalog

import (
	"strings"
	"testing"
)

func TestExportShapedRowDedupesWWWHost(t *testing.T) {
	raw := `{
		"programs": [{
			"id": "jasper-marketing-affiliate",
			"programma": "Jasper Marketing Affiliate",
			"fonte": "https://www.jasper.ai/legal/affiliates",
			"apply_url": "https://www.jasper.ai/legal/affiliates",
			"payout_quote": "Commission means an amount equal to 25%.",
			"last_checked": "2026-10-01",
			"status": "verified"
		}]
	}`
	export, err := Parse(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(export) != 1 || export[0].BrandDomain != "" {
		t.Fatalf("export-shaped row %#v", export)
	}
	if CatalogHost(export[0]) != "jasper.ai" {
		t.Fatalf("export host %q", CatalogHost(export[0]))
	}
	expansionRaw := strings.Join([]string{
		`{"id":"probe-jasper","programma":"Probe Jasper","vendor":"Jasper","brand_domain":"jasper.ai","category":"ai-writing","source_url":"https://jasper.ai/affiliates","commission_quote":"Example only: 10%.","last_checked":"2026-12-11","apply_url":"https://jasper.ai/affiliates"}`,
		`{"id":"probe-www","programma":"Probe WWW","vendor":"Jasper","brand_domain":"www.jasper.ai","category":"ai-writing","source_url":"https://www.jasper.ai/affiliates","commission_quote":"Example only: 10%.","last_checked":"2026-12-11","apply_url":"https://www.jasper.ai/affiliates"}`,
		`{"id":"probe-other","programma":"Probe Other","vendor":"Other","brand_domain":"other.example","category":"ai-writing","source_url":"https://other.example/affiliates","commission_quote":"Example only: 10%.","last_checked":"2026-12-11","apply_url":"https://other.example/affiliates"}`,
	}, "\n")
	expansion, rejected, err := ParseExpansion(strings.NewReader(expansionRaw))
	if err != nil {
		t.Fatal(err)
	}
	if len(rejected) != 0 || len(expansion) != 3 {
		t.Fatalf("expansion %d rejected %#v", len(expansion), rejected)
	}
	stored, report := prepareImport(export, expansion, map[string]string{"jasper-marketing-affiliate": "ai-writing"})
	skipped := map[string]bool{}
	for _, action := range report.Actions {
		if action.Kind == "skip" && action.Detail == "brand domain already in the export" {
			skipped[action.ID] = true
		}
	}
	if !skipped["probe-jasper"] || !skipped["probe-www"] || skipped["probe-other"] {
		t.Fatalf("skipped %#v report %#v", skipped, report.Actions)
	}
	ids := map[string]bool{}
	for _, p := range stored {
		ids[p.ID] = true
	}
	if !ids["jasper-marketing-affiliate"] || !ids["probe-other"] || ids["probe-jasper"] || ids["probe-www"] {
		t.Fatalf("stored %#v", ids)
	}
}
