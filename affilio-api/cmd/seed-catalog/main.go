// Command seed-catalog imports tracked affiliate programs into listed offers.
// The default is a dry-run. -write stores rows. The key is the program id, so
// a second write creates nothing new. -coverage prints quoted and total
// counts per category and listing_trust counts, plus unmapped export rows.
// It exits non-zero when a category has fewer than 15 quoted or 20 total.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
			resolvedMap = findCatalog("category-map.json", *catalogDir)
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
			resolvedWhy = findCatalog("export-why.json", *catalogDir)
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
		seedcatalog.AttachExportWhy(programs, why)
		resolvedExpansion := *expansionPath
		if resolvedExpansion == "" {
			resolvedExpansion = findCatalog("expansion.jsonl", *catalogDir)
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
		if text != "" {
			fmt.Print(text)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
			os.Exit(1)
		}
	}
}

// findCatalog locates catalog/<name>. An explicit directory wins. Otherwise
// the search walks from the working directory up to the filesystem root, then
// from the binary's directory, and returns the first catalog/<name> that exists.
func findCatalog(name, catalogDir string) string {
	if dir := strings.TrimSpace(catalogDir); dir != "" {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return path
		}
		return ""
	}
	return findCatalogIn(catalogSearchRoots(), name)
}

func catalogSearchRoots() []string {
	var roots []string
	if wd, err := os.Getwd(); err == nil {
		roots = append(roots, parentDirs(wd)...)
	}
	if exe, err := os.Executable(); err == nil {
		roots = append(roots, parentDirs(filepath.Dir(exe))...)
	}
	return roots
}

func findCatalogIn(roots []string, name string) string {
	seen := map[string]struct{}{}
	for _, dir := range roots {
		if _, ok := seen[dir]; ok {
			continue
		}
		seen[dir] = struct{}{}
		path := filepath.Join(dir, "catalog", name)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

func parentDirs(start string) []string {
	var out []string
	dir := filepath.Clean(start)
	for {
		out = append(out, dir)
		parent := filepath.Dir(dir)
		if parent == dir {
			return out
		}
		dir = parent
	}
}
