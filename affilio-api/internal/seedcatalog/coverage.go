package seedcatalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"affilio-api/internal/catalogtax"
	"affilio-api/internal/database"
)

// ErrCoverageShort means a taxonomy category has fewer than 15 quoted
// commission texts or fewer than 20 listed offers.
var ErrCoverageShort = errors.New("coverage short")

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

// WhyNote is the demand evidence for one export program id.
type WhyNote struct {
	Why string `json:"why"`
	URL string `json:"why_url"`
}

// LoadExportWhy reads catalog/export-why.json. An id maps to why and why_url.
func LoadExportWhy(path string) (map[string]WhyNote, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var decoded map[string]WhyNote
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}
	out := make(map[string]WhyNote, len(decoded))
	for id, note := range decoded {
		id = strings.TrimSpace(id)
		note.Why = strings.TrimSpace(note.Why)
		note.URL = strings.TrimSpace(note.URL)
		if id == "" {
			return nil, fmt.Errorf("export why has an empty id")
		}
		if (note.Why == "") != (note.URL == "") {
			return nil, fmt.Errorf("export why %s needs both why and why_url", id)
		}
		out[id] = note
	}
	return out, nil
}

// AttachExportWhy copies demand evidence onto export programs. A program that
// already has why keeps it.
func AttachExportWhy(programs []Program, notes map[string]WhyNote) {
	if len(notes) == 0 {
		return
	}
	for i := range programs {
		note, ok := notes[strings.TrimSpace(programs[i].ID)]
		if !ok {
			continue
		}
		// why and why_url are kept for a later trending sort. They are not listing fields.
		if strings.TrimSpace(programs[i].Why) == "" {
			programs[i].Why = note.Why
		}
		if strings.TrimSpace(programs[i].WhyURL) == "" {
			programs[i].WhyURL = note.URL
		}
	}
}

// CoverageCounts is quoted and total listed offers for one category.
type CoverageCounts struct {
	Quoted int `json:"quoted"`
	Total  int `json:"total"`
}

// LoadCoverageFixture reads a slug to quoted/total object.
func LoadCoverageFixture(path string) (quoted, total map[string]int, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var decoded map[string]CoverageCounts
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, nil, err
	}
	quoted = map[string]int{}
	total = map[string]int{}
	for slug, counts := range decoded {
		quoted[slug] = counts.Quoted
		total[slug] = counts.Total
	}
	return quoted, total, nil
}

// CoverageGate fails when any taxonomy slug has fewer than 15 quoted
// commission texts or fewer than 20 listed offers. A quoted row has
// commission text other than "terms on application".
func CoverageGate(quoted, total map[string]int) error {
	var problems []string
	for _, slug := range catalogtax.Slugs() {
		if quoted[slug] < 15 {
			problems = append(problems, fmt.Sprintf("%s quoted=%d", slug, quoted[slug]))
		}
		if total[slug] < 20 {
			problems = append(problems, fmt.Sprintf("%s total=%d", slug, total[slug]))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrCoverageShort, strings.Join(problems, ", "))
}

// CategoryCoverage is quoted and total listed offers for one taxonomy slug.
type CategoryCoverage struct {
	Slug   string `json:"slug"`
	Quoted int    `json:"quoted"`
	Total  int    `json:"total"`
}

// CoverageReport is the same count seed-catalog -coverage prints.
// Categories lists every taxonomy slug, including zeros. None is offers
// with no category. OK is false when any slug is under 15 quoted or 20 total.
type CoverageReport struct {
	Categories []CategoryCoverage `json:"categories"`
	None       CoverageCounts     `json:"none"`
	Trust      map[string]int     `json:"trust"`
	Unmapped   []string           `json:"unmapped"`
	Offers     int                `json:"offers"`
}

// OK reports the -coverage gate: every taxonomy slug has at least 15 quoted
// commission texts and 20 listed offers.
func (r CoverageReport) OK() bool {
	return r.Gate() == nil
}

// Gate is the -coverage failure, with the short categories named.
func (r CoverageReport) Gate() error {
	quoted := map[string]int{}
	total := map[string]int{}
	for _, row := range r.Categories {
		quoted[row.Slug] = row.Quoted
		total[row.Slug] = row.Total
	}
	return CoverageGate(quoted, total)
}

// Text is the seed-catalog -coverage printout.
func (r CoverageReport) Text() string {
	var b strings.Builder
	b.WriteString("coverage\n")
	for _, row := range r.Categories {
		fmt.Fprintf(&b, "category %s quoted=%d total=%d\n", row.Slug, row.Quoted, row.Total)
	}
	fmt.Fprintf(&b, "category (none) quoted=%d total=%d\n", r.None.Quoted, r.None.Total)
	for _, trust := range []string{TrustVerified, TrustJoined, TrustUnverified} {
		fmt.Fprintf(&b, "trust %s=%d\n", trust, r.Trust[trust])
	}
	var extra []string
	for trust := range r.Trust {
		if trust != TrustVerified && trust != TrustJoined && trust != TrustUnverified {
			extra = append(extra, trust)
		}
	}
	sort.Strings(extra)
	for _, trust := range extra {
		fmt.Fprintf(&b, "trust %s=%d\n", trust, r.Trust[trust])
	}
	for _, id := range r.Unmapped {
		fmt.Fprintf(&b, "unmapped %s\n", id)
	}
	fmt.Fprintf(&b, "offers=%d\n", r.Offers)
	return b.String()
}

// Coverage counts listed offers per taxonomy slug and per listing_trust.
// Every taxonomy slug is included, including zeros. Rows with no category
// are None.
func Coverage(ctx context.Context, db *database.DB) (CoverageReport, error) {
	return coverageOn(ctx, db.Pool)
}

func coverageOn(ctx context.Context, q catalogDB) (CoverageReport, error) {
	rows, err := q.Query(ctx, `
SELECT COALESCE(category, ''), listing_trust,
       COUNT(*) FILTER (
         WHERE btrim(commission_text) <> ''
           AND lower(btrim(commission_text)) <> 'terms on application'
       ),
       COUNT(*)
FROM offers
WHERE status = 'listed'
GROUP BY 1, 2`)
	if err != nil {
		return CoverageReport{}, err
	}
	defer rows.Close()
	byCategory := map[string]int{}
	quotedByCategory := map[string]int{}
	byTrust := map[string]int{
		TrustVerified:   0,
		TrustJoined:     0,
		TrustUnverified: 0,
	}
	for rows.Next() {
		var category, trust string
		var quoted, n int
		if err := rows.Scan(&category, &trust, &quoted, &n); err != nil {
			return CoverageReport{}, err
		}
		byCategory[category] += n
		quotedByCategory[category] += quoted
		byTrust[trust] += n
	}
	if err := rows.Err(); err != nil {
		return CoverageReport{}, err
	}
	report := CoverageReport{
		Trust:    byTrust,
		None:     CoverageCounts{Quoted: quotedByCategory[""], Total: byCategory[""]},
		Unmapped: []string{},
	}
	for _, slug := range catalogtax.Slugs() {
		report.Categories = append(report.Categories, CategoryCoverage{
			Slug:   slug,
			Quoted: quotedByCategory[slug],
			Total:  byCategory[slug],
		})
		report.Offers += byCategory[slug]
	}
	report.Offers += byCategory[""]
	unmapped, err := q.Query(ctx, `
SELECT COALESCE(NULLIF(seed_program_id, ''), id::text)
FROM offers
WHERE status = 'listed' AND category IS NULL
ORDER BY 1`)
	if err != nil {
		return CoverageReport{}, err
	}
	defer unmapped.Close()
	for unmapped.Next() {
		var id string
		if err := unmapped.Scan(&id); err != nil {
			return CoverageReport{}, err
		}
		report.Unmapped = append(report.Unmapped, id)
	}
	if err := unmapped.Err(); err != nil {
		return CoverageReport{}, err
	}
	return report, nil
}

// CoverageText counts listed offers per taxonomy slug and per listing_trust.
// Every taxonomy slug is printed, including zeros, with quoted and total.
// Rows with no category are "(none)". A category under 15 quoted or 20 total
// returns ErrCoverageShort after the text, so the command can print the
// report and exit non-zero.
func CoverageText(ctx context.Context, db *database.DB) (string, error) {
	report, err := Coverage(ctx, db)
	if err != nil {
		return "", err
	}
	text := report.Text()
	quoted := map[string]int{}
	total := map[string]int{}
	for _, row := range report.Categories {
		quoted[row.Slug] = row.Quoted
		total[row.Slug] = row.Total
	}
	if err := CoverageGate(quoted, total); err != nil {
		return text, err
	}
	return text, nil
}
