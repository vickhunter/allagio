package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindCatalogWalksParentsAndHonorsFlag(t *testing.T) {
	root := t.TempDir()
	catalog := filepath.Join(root, "catalog")
	if err := os.Mkdir(catalog, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "category-map.json"
	if err := os.WriteFile(filepath.Join(catalog, name), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "affilio-api", "cmd", "seed-catalog")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	got := findCatalogIn(parentDirs(nested), name)
	if got != filepath.Join(catalog, name) {
		t.Fatalf("walked to %q", got)
	}
	flagDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(flagDir, "expansion.jsonl"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findCatalog("expansion.jsonl", flagDir); got != filepath.Join(flagDir, "expansion.jsonl") {
		t.Fatalf("flag dir %q", got)
	}
	if got := findCatalog("missing.json", flagDir); got != "" {
		t.Fatalf("missing file returned %q", got)
	}
}
