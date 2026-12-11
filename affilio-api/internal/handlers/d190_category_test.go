package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"affilio-api/internal/dcp"
	"affilio-api/internal/seedcatalog"
)

func TestD190CatalogCategories(t *testing.T) {
	t.Run("an agent searches category=ai-video and gets only ai-video rows, each with listing_trust", func(t *testing.T) {
		db, cleanup := setupTestDB(t)
		defer cleanup()
		ctx := context.Background()
		video := seedProgram("runway-example", "Runway Example", "ai-video")
		writing := seedProgram("jasper-example", "Jasper Example", "ai-writing")
		categories := map[string]string{video.ID: "ai-video", writing.ID: "ai-writing"}
		if _, err := seedcatalog.ApplySources(ctx, db, []seedcatalog.Program{video, writing}, nil, categories, true); err != nil {
			t.Fatal(err)
		}
		r := publicOfferRouter(db)
		rec, body := doJSON(t, r, http.MethodGet, "/v1/offers?category=ai-video", "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("search %d %s", rec.Code, rec.Body.String())
		}
		offers, _ := body["offers"].([]interface{})
		if len(offers) != 1 {
			t.Fatalf("offers %#v", body["offers"])
		}
		item := offers[0].(map[string]interface{})
		if item["category"] != "ai-video" {
			t.Fatalf("category %#v", item["category"])
		}
		if item["listing_trust"] == "" || item["listing_trust"] == nil {
			t.Fatalf("listing_trust %#v", item["listing_trust"])
		}
		if item["product_name"] != "Runway Example" {
			t.Fatalf("name %#v", item["product_name"])
		}

		all, allBody := doJSON(t, r, http.MethodGet, "/v1/offers", "", nil)
		if all.Code != http.StatusOK {
			t.Fatal(all.Body.String())
		}
		rows, _ := allBody["offers"].([]interface{})
		if len(rows) != 2 {
			t.Fatalf("unfiltered %#v", allBody["offers"])
		}
		for _, raw := range rows {
			item := raw.(map[string]interface{})
			if _, ok := item["category"]; !ok {
				t.Fatalf("row missing category %#v", item)
			}
			if _, ok := item["listing_trust"]; !ok {
				t.Fatalf("row missing listing_trust %#v", item)
			}
		}
		unknown, _ := doJSON(t, r, http.MethodGet, "/v1/offers?category=other", "", nil)
		if unknown.Code != http.StatusBadRequest || !strings.Contains(unknown.Body.String(), "category_unknown") {
			t.Fatalf("unknown category %d %s", unknown.Code, unknown.Body.String())
		}

		srv := httptest.NewServer(r)
		defer srv.Close()
		found, err := dcp.CallTool(&dcp.Client{BaseURL: srv.URL, HTTP: srv.Client()}, "browse_offers", map[string]interface{}{"category": "ai-video"})
		if err != nil {
			t.Fatal(err)
		}
		mcpOffers, _ := found["offers"].([]interface{})
		if len(mcpOffers) != 1 {
			t.Fatalf("mcp %#v", found["offers"])
		}
		mcpItem := mcpOffers[0].(map[string]interface{})
		if mcpItem["category"] != "ai-video" || mcpItem["listing_trust"] == nil || mcpItem["listing_trust"] == "" {
			t.Fatalf("mcp row %#v", mcpItem)
		}
		every, err := dcp.CallTool(&dcp.Client{BaseURL: srv.URL, HTTP: srv.Client()}, "browse_offers", map[string]interface{}{})
		if err != nil {
			t.Fatal(err)
		}
		everyRows, _ := every["offers"].([]interface{})
		if len(everyRows) != 2 {
			t.Fatalf("mcp all %#v", every["offers"])
		}
		for _, raw := range everyRows {
			item := raw.(map[string]interface{})
			if _, ok := item["category"]; !ok {
				t.Fatalf("mcp row missing category %#v", item)
			}
		}
	})

	t.Run("a row in expansion.jsonl whose brand domain is already in the export is skipped and logged", func(t *testing.T) {
		db, cleanup := setupTestDB(t)
		defer cleanup()
		ctx := context.Background()
		export := seedProgram("export-video", "Export Video", "ai-video")
		export.BrandDomain = "taken.example"
		expansion := seedProgram("expansion-video", "Expansion Video", "ai-video")
		expansion.BrandDomain = "https://taken.example/affiliates"
		expansion.Taxonomy = "ai-video"
		report, err := seedcatalog.ApplySources(ctx, db, []seedcatalog.Program{export}, []seedcatalog.Program{expansion}, map[string]string{export.ID: "ai-video"}, true)
		if err != nil {
			t.Fatal(err)
		}
		text := report.Text(true)
		if !strings.Contains(text, "skip expansion-video brand domain already in the export") {
			t.Fatalf("log:\n%s", text)
		}
		var n int
		if err := db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM offers`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("offers %d", n)
		}
	})

	t.Run("running the import twice leaves the row count unchanged", func(t *testing.T) {
		db, cleanup := setupTestDB(t)
		defer cleanup()
		ctx := context.Background()
		programs, rejected, err := seedcatalog.ParseExpansionFile("../seedcatalog/testdata/expansion.jsonl")
		if err != nil {
			t.Fatal(err)
		}
		if len(rejected) != 0 || len(programs) == 0 {
			t.Fatalf("fixture programs %d rejected %#v", len(programs), rejected)
		}
		first, err := seedcatalog.ApplySources(ctx, db, nil, programs, map[string]string{}, true)
		if err != nil {
			t.Fatal(err)
		}
		if first.Create != len(programs) {
			t.Fatalf("first create %d report:\n%s", first.Create, first.Text(true))
		}
		var before int
		if err := db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM offers`).Scan(&before); err != nil {
			t.Fatal(err)
		}
		second, err := seedcatalog.ApplySources(ctx, db, nil, programs, map[string]string{}, true)
		if err != nil {
			t.Fatal(err)
		}
		if second.Create != 0 {
			t.Fatalf("second create %d", second.Create)
		}
		var after int
		if err := db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM offers`).Scan(&after); err != nil {
			t.Fatal(err)
		}
		if before != after || after != len(programs) {
			t.Fatalf("before %d after %d", before, after)
		}
	})

	t.Run("a row with no source_url or no verbatim quote is rejected", func(t *testing.T) {
		raw := "{\"id\":\"example-no-source\",\"category\":\"ai-video\",\"source_url\":\"\",\"commission_quote\":\"Example only: 10%.\"}\n{\"id\":\"example-no-quote\",\"category\":\"ai-video\",\"source_url\":\"https://noquote.example/affiliates\",\"commission_quote\":\"\"}\n"
		programs, rejected, err := seedcatalog.ParseExpansion(strings.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if len(programs) != 0 {
			t.Fatalf("stored %#v", programs)
		}
		got := map[string]string{}
		for _, action := range rejected {
			if action.Kind != "reject" {
				t.Fatalf("kind %#v", action)
			}
			got[action.ID] = action.Detail
		}
		if got["example-no-source"] != "no_source_url" || got["example-no-quote"] != "no_commission_quote" {
			t.Fatalf("rejected %#v", rejected)
		}
	})
}

func seedProgram(id, name, slug string) seedcatalog.Program {
	return seedcatalog.Program{
		ID:          id,
		Programma:   name,
		Vendor:      name,
		Category:    slug,
		PayoutQuote: "Earn 20% of the first payment.",
		Fonte:       "https://" + id + ".example/affiliates",
		ApplyURL:    "https://" + id + ".example/affiliates",
		Status:      "verified",
		LastChecked: "2026-12-01",
	}
}
