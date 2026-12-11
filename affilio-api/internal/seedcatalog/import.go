package seedcatalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"

	"affilio-api/internal/database"
)

// ErrCatalogDocument means the body is not a catalog document, or both
// programs and expansion are empty.
var ErrCatalogDocument = errors.New("catalog document")

// ImportRequest is one catalog import. Export rows are the programs array.
// Expansion rows have already passed ProgramsFromExpansion. Rejected are the
// rows that failed that check. Categories maps an export id to a taxonomy
// slug. Why is the export demand evidence.
type ImportRequest struct {
	Export     []Program
	Expansion  []Program
	Rejected   []Action
	Categories map[string]string
	Why        map[string]WhyNote
}

// Import is the catalog write seed-catalog and POST /admin/v1/catalog/import
// both use. The rows and the coverage query run in one transaction. write
// false rolls that transaction back, so coverage is the catalog the import
// would leave and no offer row is stored. Rejected expansion rows are listed
// on the report and are not stored.
func Import(ctx context.Context, db *database.DB, req ImportRequest, write bool) (Report, CoverageReport, error) {
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return Report{}, CoverageReport{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	report, coverage, err := importOn(ctx, tx, req)
	if err != nil {
		return report, coverage, err
	}
	if !write {
		return report, coverage, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return report, coverage, err
	}
	return report, coverage, nil
}

func importOn(ctx context.Context, q catalogDB, req ImportRequest) (Report, CoverageReport, error) {
	export := append([]Program(nil), req.Export...)
	AttachExportWhy(export, req.Why)
	report, err := applySources(ctx, q, export, req.Expansion, req.Categories, true)
	if err != nil {
		return report, CoverageReport{}, err
	}
	if len(req.Rejected) > 0 {
		actions := make([]Action, 0, len(req.Rejected)+len(report.Actions))
		actions = append(actions, req.Rejected...)
		actions = append(actions, report.Actions...)
		report.Actions = actions
	}
	coverage, err := coverageOn(ctx, q)
	if err != nil {
		return report, CoverageReport{}, err
	}
	return report, coverage, nil
}

// ParseCatalogDocument reads {"programs":[...], "expansion":[...]}.
// Both keys are required. An empty pair, a missing key, another shape, or
// trailing JSON is ErrCatalogDocument. Expansion rows are validated by
// ProgramsFromExpansion.
func ParseCatalogDocument(r io.Reader) (ImportRequest, error) {
	dec := json.NewDecoder(r)
	var raw map[string]json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return ImportRequest{}, ErrCatalogDocument
	}
	if dec.More() {
		return ImportRequest{}, ErrCatalogDocument
	}
	programsRaw, okP := raw["programs"]
	expansionRaw, okE := raw["expansion"]
	if !okP || !okE || len(raw) != 2 {
		return ImportRequest{}, ErrCatalogDocument
	}
	if bytes.Equal(bytes.TrimSpace(programsRaw), []byte("null")) || bytes.Equal(bytes.TrimSpace(expansionRaw), []byte("null")) {
		return ImportRequest{}, ErrCatalogDocument
	}
	programs, err := Parse(bytes.NewReader(append(append([]byte(`{"programs":`), programsRaw...), '}')))
	if err != nil {
		return ImportRequest{}, ErrCatalogDocument
	}
	var rows []ExpansionRow
	if err := json.Unmarshal(expansionRaw, &rows); err != nil {
		return ImportRequest{}, ErrCatalogDocument
	}
	if len(programs) == 0 && len(rows) == 0 {
		return ImportRequest{}, ErrCatalogDocument
	}
	expansion, rejected := ProgramsFromExpansion(rows)
	return ImportRequest{Export: programs, Expansion: expansion, Rejected: rejected}, nil
}
