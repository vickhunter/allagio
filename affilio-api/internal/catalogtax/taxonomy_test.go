package catalogtax

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratedJSONMatchesTaxonomy(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "ui", "landing", "public", "categories.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got []Category
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	want := All()
	if len(got) != len(want) {
		t.Fatalf("categories.json has %d entries, taxonomy has %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("categories.json[%d] = %+v, taxonomy = %+v", i, got[i], want[i])
		}
	}
	sql, err := os.ReadFile(filepath.Join(root, "affilio-api", "internal", "migrations", "071_offer_category.sql"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(sql)
	for _, c := range want {
		if !strings.Contains(text, "'"+c.Slug+"'") {
			t.Fatalf("migration is missing slug %s", c.Slug)
		}
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "ui", "landing", "public", "categories.json")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("repo root not found")
		}
		dir = parent
	}
}
