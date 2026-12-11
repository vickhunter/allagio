// Command seed-catalog imports tracked affiliate programs into listed offers.
// The default is a dry-run. -write stores rows. The key is the program id, so
// a second write creates nothing new. -coverage prints category and
// listing_trust counts from the database, plus unmapped export rows.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"affilio-api/internal/database"
	"affilio-api/internal/seedcatalog"
)

func main() {
	file := flag.String("file", "", "path to affiliate programs JSON")
	write := flag.Bool("write", false, "store listings (default is a dry-run)")
	coverage := flag.Bool("coverage", false, "print category and listing_trust counts")
	mapPath := flag.String("map", "", "program id to category slug JSON (default catalog/category-map.json)")
	expansionPath := flag.String("expansion", "", "expansion JSONL (default catalog/expansion.jsonl)")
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
			resolvedMap = findCatalog("category-map.json")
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
		resolvedExpansion := *expansionPath
		if resolvedExpansion == "" {
			resolvedExpansion = findCatalog("expansion.jsonl")
		}
		expansion, rejected, err := seedcatalog.ParseExpansionFile(resolvedExpansion)
		if err != nil {
			fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
			os.Exit(1)
		}
		report, err := seedcatalog.ApplySources(ctx, db, programs, expansion, categories, *write)
		if err != nil {
			fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
			os.Exit(1)
		}
		for _, action := range rejected {
			fmt.Printf("%s %s %s\n", action.Kind, action.ID, action.Detail)
		}
		fmt.Print(report.Text(*write))
		if len(rejected) > 0 {
			os.Exit(1)
		}
	}
	if *coverage {
		text, err := seedcatalog.CoverageText(ctx, db)
		if err != nil {
			fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
			os.Exit(1)
		}
		fmt.Print(text)
	}
}

func findCatalog(name string) string {
	for _, dir := range []string{".", ".."} {
		path := filepath.Join(dir, "catalog", name)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}
