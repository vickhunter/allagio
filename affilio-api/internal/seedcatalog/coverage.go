package seedcatalog

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"affilio-api/internal/catalogtax"
	"affilio-api/internal/database"
)

// LoadCategoryMap reads a JSON object of program id to taxonomy slug.
func LoadCategoryMap(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var decoded map[string]string
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(decoded))
	for id, slug := range decoded {
		id = strings.TrimSpace(id)
		slug = strings.TrimSpace(slug)
		if id == "" {
			return nil, fmt.Errorf("category map has an empty id")
		}
		if !catalogtax.Known(slug) {
			return nil, fmt.Errorf("category map %s has unknown slug %q", id, slug)
		}
		out[id] = slug
	}
	return out, nil
}

// CoverageText counts listed offers per taxonomy slug and per listing_trust.
// Every taxonomy slug is printed, including zeros. Rows with no category
// are "(none)".
func CoverageText(ctx context.Context, db *database.DB) (string, error) {
	rows, err := db.Pool.Query(ctx, `
SELECT COALESCE(category, ''), listing_trust, COUNT(*)
FROM offers
WHERE status = 'listed'
GROUP BY 1, 2`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	byCategory := map[string]int{}
	byTrust := map[string]int{
		TrustVerified:   0,
		TrustJoined:     0,
		TrustUnverified: 0,
	}
	for rows.Next() {
		var category, trust string
		var n int
		if err := rows.Scan(&category, &trust, &n); err != nil {
			return "", err
		}
		byCategory[category] += n
		byTrust[trust] += n
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("coverage\n")
	for _, slug := range catalogtax.Slugs() {
		fmt.Fprintf(&b, "category %s=%d\n", slug, byCategory[slug])
	}
	fmt.Fprintf(&b, "category (none)=%d\n", byCategory[""])
	for _, trust := range []string{TrustVerified, TrustJoined, TrustUnverified} {
		fmt.Fprintf(&b, "trust %s=%d\n", trust, byTrust[trust])
	}
	var extra []string
	for trust := range byTrust {
		if trust != TrustVerified && trust != TrustJoined && trust != TrustUnverified {
			extra = append(extra, trust)
		}
	}
	sort.Strings(extra)
	for _, trust := range extra {
		fmt.Fprintf(&b, "trust %s=%d\n", trust, byTrust[trust])
	}
	unmapped, err := db.Pool.Query(ctx, `
SELECT COALESCE(NULLIF(seed_program_id, ''), id::text)
FROM offers
WHERE status = 'listed' AND category IS NULL
ORDER BY 1`)
	if err != nil {
		return "", err
	}
	defer unmapped.Close()
	for unmapped.Next() {
		var id string
		if err := unmapped.Scan(&id); err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "unmapped %s\n", id)
	}
	if err := unmapped.Err(); err != nil {
		return "", err
	}
	return b.String(), nil
}
