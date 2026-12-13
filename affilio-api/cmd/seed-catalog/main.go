// Command seed-catalog imports tracked affiliate programs into listed offers.
// The default is a dry-run. -write stores rows. The key is the program id, so
// a second write creates nothing new. -coverage prints quoted and total
// counts per category and listing_trust counts, plus unmapped export rows.
// With -file, those counts are the catalog the import would leave, including
// a dry run that stores nothing. Without -file, -coverage reads what is
// already stored. It exits non-zero when a category has fewer than 15 quoted
// or 20 total.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"affilio-api/internal/database"
	"affilio-api/internal/seedcatalog"
)

func main() {
	file := flag.String("file", "", "path to affiliate programs JSON")
	write := flag.Bool("write", false, "store listings (default is a dry-run)")
	coverage := flag.Bool("coverage", false, "print category and listing_trust counts")
	catalogDir := flag.String("catalog", "", "directory of category-map.json, expansion.jsonl, and export-why.json (default: catalog/ found by walking up from the working directory, then from the binary)")
	mapPath := flag.String("map", "", "program id to category slug JSON (default: <catalog>/category-map.json)")
	whyPath := flag.String("why", "", "export id to why JSON (default: <catalog>/export-why.json)")
	expansionPath := flag.String("expansion", "", "expansion JSONL (default: <catalog>/expansion.jsonl)")
	flag.Parse()
	if *file == "" && !*coverage {
		fmt.Fprintln(os.Stderr, "seed-catalog: -file is required")
		os.Exit(2)
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgresql://affilio:password@127.0.0.1:5432/affilio"
	}
	ctx := context.Background()
	db, err := database.Connect(ctx, dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	if *file != "" {
		programs, err := seedcatalog.ParseFile(*file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
			os.Exit(1)
		}
		resolvedMap := *mapPath
		if resolvedMap == "" {
			resolvedMap = seedcatalog.FindCatalogFile("category-map.json", *catalogDir)
		}
		if resolvedMap == "" {
			fmt.Fprintln(os.Stderr, "seed-catalog: category map not found")
			os.Exit(1)
		}
		categories, err := seedcatalog.LoadCategoryMap(resolvedMap)
		if err != nil {
			fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
			os.Exit(1)
		}
		resolvedWhy := *whyPath
		if resolvedWhy == "" {
			resolvedWhy = seedcatalog.FindCatalogFile("export-why.json", *catalogDir)
		}
		if resolvedWhy == "" {
			fmt.Fprintln(os.Stderr, "seed-catalog: export why not found")
			os.Exit(1)
		}
		why, err := seedcatalog.LoadExportWhy(resolvedWhy)
		if err != nil {
			fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
			os.Exit(1)
		}
		resolvedExpansion := *expansionPath
		if resolvedExpansion == "" {
			resolvedExpansion = seedcatalog.FindCatalogFile("expansion.jsonl", *catalogDir)
		}
		expansion, rejected, err := seedcatalog.ParseExpansionFile(resolvedExpansion)
		if err != nil {
			fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
			os.Exit(1)
		}
		report, planned, err := seedcatalog.Import(ctx, db, seedcatalog.ImportRequest{
			Export:     programs,
			Expansion:  expansion,
			Rejected:   rejected,
			Categories: categories,
			Why:        why,
		}, *write)
		if err != nil {
			fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
			os.Exit(1)
		}
		fmt.Print(report.Text(*write))
		if len(rejected) > 0 {
			os.Exit(1)
		}
		if *coverage {
			fmt.Print(planned.Text())
			if err := planned.Gate(); err != nil {
				fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
				os.Exit(1)
			}
		}
		return
	}
	if *coverage {
		text, err := seedcatalog.CoverageText(ctx, db)
		if text != "" {
			fmt.Print(text)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
			os.Exit(1)
		}
	}
}
