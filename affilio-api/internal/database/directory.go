package database

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	DirectoryMaker     = "maker"
	DirectoryPublisher = "publisher"
	fallbackSlug       = "profile"
)

var slugGap = regexp.MustCompile(`[^a-z0-9]+`)

// DirectoryText is what the owner wrote for the public list.
type DirectoryText struct {
	Name      string   `json:"name"`
	Summary   string   `json:"summary"`
	Website   string   `json:"website"`
	Groups    []string `json:"groups"`
	Languages []string `json:"languages"`
	Audience  string   `json:"audience,omitempty"`
	Welcomes  []string `json:"welcomes,omitempty"`
	Refuses   []string `json:"refuses,omitempty"`
}

// DirectoryEntry is one side of an account in the public list. ListedAt is nil
// until the owner chooses to be listed.
type DirectoryEntry struct {
	DirectoryText
	AccountID  string
	Kind       string
	Slug       string
	ListedAt   *time.Time
	OpenOffers int
	Verified   bool
}

// DirectoryOffer is an open offer of a listed account. Terms is set for an
// offer between agents, and the other fields for a referral program.
type DirectoryOffer struct {
	ID              string
	Terms           []byte
	Title           string
	CommissionType  string
	CommissionValue float64
	Currency        string
}

type DirectoryQuery struct {
	Kind      string
	Text      string
	Group     string
	Language  string
	AfterTime *time.Time
	AfterSlug string
	Limit     int
}

// directoryColumns reads an entry e. Open offers and the proved domain come
// from every owner row of the account.
var directoryColumns = `
e.account_id::text, e.kind, e.slug, e.name, e.summary, e.website, e.groups, e.languages, e.audience, e.welcomes, e.refuses, e.listed_at,
(SELECT COUNT(*) ` + directoryDeals + `) + (SELECT COUNT(*) ` + directoryPrograms + `),
EXISTS(SELECT 1 FROM owners o JOIN sites s ON s.id=o.site_id
  WHERE COALESCE(o.account_id,o.id)=e.account_id AND s.verified_at IS NOT NULL AND ` + directoryHost("s.domain") + `=` + directoryHost("e.website") + `)
OR EXISTS(SELECT 1 FROM owners o JOIN products p ON p.maker_id=o.maker_id
  WHERE COALESCE(o.account_id,o.id)=e.account_id AND p.verified_at IS NOT NULL AND ` + directoryHost("p.website_url") + `=` + directoryHost("e.website") + `)`

// An offer that pays belongs to the maker side, and any other to the publisher
// side.
const directoryDeals = `FROM orp_offers s JOIN owners o ON o.id=s.owner_id
 WHERE COALESCE(o.account_id,o.id)=e.account_id AND s.listed AND (s.expires_at IS NULL OR s.expires_at>NOW())
   AND (s.terms->'obligations' @> '[{"action":"pay","by":"offerer"}]') = (e.kind='maker')`

const directoryPrograms = `FROM offers f JOIN products p ON p.id=f.product_id JOIN owners o ON o.maker_id=p.maker_id
 WHERE e.kind='maker' AND COALESCE(o.account_id,o.id)=e.account_id AND f.status='listed'`

func directoryHost(column string) string {
	return `regexp_replace(lower(` + column + `), '^(https?://)?(www\.)?([^/:?#]+).*$', '\3')`
}

const accountHead = `(SELECT COALESCE(account_id,id) FROM owners WHERE id=$1::uuid)`

func scanDirectoryEntry(row pgx.CollectableRow) (DirectoryEntry, error) {
	var e DirectoryEntry
	err := row.Scan(&e.AccountID, &e.Kind, &e.Slug, &e.Name, &e.Summary, &e.Website, &e.Groups, &e.Languages, &e.Audience,
		&e.Welcomes, &e.Refuses, &e.ListedAt, &e.OpenOffers, &e.Verified)
	return e, err
}

// DirectoryEntries returns what the account of ownerID wrote, listed or not.
func (d *DB) DirectoryEntries(ctx context.Context, ownerID string) ([]DirectoryEntry, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT `+directoryColumns+` FROM directory_entries e WHERE e.account_id=`+accountHead+` ORDER BY e.kind`, ownerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanDirectoryEntry)
}

// DirectoryProfile returns pgx.ErrNoRows for a name that is not listed,
// whatever the reason.
func (d *DB) DirectoryProfile(ctx context.Context, kind, slug string) (DirectoryEntry, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT `+directoryColumns+` FROM directory_entries e
WHERE e.kind=$1 AND e.slug=$2 AND e.listed_at IS NOT NULL`, kind, slug)
	if err != nil {
		return DirectoryEntry{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanDirectoryEntry)
}

// DirectoryOffers returns the newest open offers that the entry counts.
func (d *DB) DirectoryOffers(ctx context.Context, e DirectoryEntry, limit int) ([]DirectoryOffer, error) {
	rows, err := d.Pool.Query(ctx, `
WITH e AS (SELECT * FROM directory_entries WHERE account_id=$1::uuid AND kind=$2)
SELECT id, terms, title, kind, value, currency FROM (
  SELECT s.id, s.terms::text::bytea AS terms, '' AS title, '' AS kind, 0::float8 AS value, '' AS currency, s.created_at FROM e, LATERAL (SELECT s.* `+directoryDeals+`) s
  UNION ALL
  SELECT f.id, NULL, f.name, f.commission_type, f.commission_value, f.commission_currency, f.created_at FROM e,
    LATERAL (SELECT f.id::text, p.name, f.commission_type, f.commission_value::float8, COALESCE(f.commission_currency,'') AS commission_currency, f.created_at::timestamptz `+directoryPrograms+`) f
) open ORDER BY created_at DESC, id LIMIT $3`, e.AccountID, e.Kind, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[DirectoryOffer])
}

// Directory returns one page of the listed entries, newest first, and how many
// match in all.
func (d *DB) Directory(ctx context.Context, q DirectoryQuery) ([]DirectoryEntry, int, error) {
	const matching = `
FROM directory_entries e
WHERE e.kind=$1 AND e.listed_at IS NOT NULL
  AND ($2='' OR strpos(lower(concat_ws(' ', e.name, e.summary, replace(array_to_string(e.groups,' '),'-',' '))), lower($2))>0)
  AND ($3='' OR $3=ANY(e.groups)) AND ($4='' OR $4=ANY(e.languages))`
	var total int
	if err := d.Pool.QueryRow(ctx, `SELECT COUNT(*)`+matching, q.Kind, q.Text, q.Group, q.Language).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := d.Pool.Query(ctx, `
SELECT `+directoryColumns+matching+`
  AND ($5::timestamptz IS NULL OR (e.listed_at, e.slug) < ($5, $6))
ORDER BY e.listed_at DESC, e.slug DESC LIMIT $7`, q.Kind, q.Text, q.Group, q.Language, q.AfterTime, q.AfterSlug, q.Limit)
	if err != nil {
		return nil, 0, err
	}
	entries, err := pgx.CollectRows(rows, scanDirectoryEntry)
	return entries, total, err
}

// SaveDirectoryText keeps the text of one side of the account. It never lists
// it: a listed entry stays listed and any other stays private.
func (d *DB) SaveDirectoryText(ctx context.Context, ownerID, kind string, text DirectoryText) error {
	return saveDirectoryText(ctx, d.Pool, ownerID, kind, text)
}

type execer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func saveDirectoryText(ctx context.Context, q execer, ownerID, kind string, text DirectoryText) error {
	_, err := q.Exec(ctx, `
INSERT INTO directory_entries(account_id, kind, name, summary, website, groups, languages, audience, welcomes, refuses)
VALUES(`+accountHead+`,$2,$3,$4,$5,$6,$7,$8,$9,$10)
ON CONFLICT (account_id, kind) DO UPDATE SET name=EXCLUDED.name, summary=EXCLUDED.summary, website=EXCLUDED.website,
  groups=EXCLUDED.groups, languages=EXCLUDED.languages, audience=EXCLUDED.audience, welcomes=EXCLUDED.welcomes,
  refuses=EXCLUDED.refuses, updated_at=NOW()`,
		ownerID, kind, text.Name, text.Summary, text.Website, text.Groups, text.Languages, text.Audience, text.Welcomes, text.Refuses)
	return err
}

// ListInDirectory saves the text and shows it to everyone. Only the signed-in
// owner may ask for this.
func (d *DB) ListInDirectory(ctx context.Context, ownerID, kind string, text DirectoryText) error {
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('directory_entries'))`); err != nil {
			return err
		}
		if err := saveDirectoryText(ctx, tx, ownerID, kind, text); err != nil {
			return err
		}
		slug, err := freeSlug(ctx, tx, kind, text.Name)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
UPDATE directory_entries SET slug=$3, listed_at=NOW()
WHERE account_id=`+accountHead+` AND kind=$2 AND listed_at IS NULL`, ownerID, kind, slug)
		return err
	})
}

func freeSlug(ctx context.Context, tx pgx.Tx, kind, name string) (string, error) {
	base := slugOf(name, fallbackSlug)
	if base == "setup" {
		base = fallbackSlug
	}
	return firstFreeSlug(base, func(slug string) (taken bool, err error) {
		err = tx.QueryRow(ctx, `
SELECT EXISTS(SELECT 1 FROM directory_entries WHERE kind=$1 AND slug=$2 AND listed_at IS NOT NULL)`, kind, slug).Scan(&taken)
		return taken, err
	})
}

func slugOf(name, fallback string) string {
	return cmp.Or(strings.Trim(slugGap.ReplaceAllString(strings.ToLower(name), "-"), "-"), fallback)
}

func firstFreeSlug(base string, isTaken func(slug string) (bool, error)) (string, error) {
	for n := 1; ; n++ {
		slug := base
		if n > 1 {
			slug = fmt.Sprintf("%s-%d", base, n)
		}
		taken, err := isTaken(slug)
		if err != nil {
			return "", err
		}
		if !taken {
			return slug, nil
		}
	}
}

// moveDirectoryEntries keeps the entries of a claim under accountID, the row
// that now heads the account. The person's own entry wins over the agent's.
func moveDirectoryEntries(ctx context.Context, tx pgx.Tx, personID, agentID, accountID string) error {
	if _, err := tx.Exec(ctx, `
DELETE FROM directory_entries a USING directory_entries p
WHERE a.account_id=$2 AND p.account_id=$1 AND a.kind=p.kind`, personID, agentID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
UPDATE directory_entries SET account_id=$3 WHERE account_id IN ($1,$2)`, personID, agentID, accountID)
	return err
}

// LeaveDirectory takes one side of the account off the list at once. The text
// stays private, for the owner to come back to.
func (d *DB) LeaveDirectory(ctx context.Context, ownerID, kind string) error {
	_, err := d.Pool.Exec(ctx, `
UPDATE directory_entries SET listed_at=NULL, slug='', updated_at=NOW()
WHERE account_id=`+accountHead+` AND kind=$2`, ownerID, kind)
	return err
}
