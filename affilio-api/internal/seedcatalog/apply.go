package seedcatalog

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"affilio-api/internal/catalogtax"
	"affilio-api/internal/database"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// catalogDB is the pool or a transaction. A transaction's Begin is a
// savepoint, so the per-row upsert can keep its own begin and commit
// inside the import transaction.
type catalogDB interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

const catalogMakerEmail = "catalog@agents.invalid"

// Action is one planned or applied program.
type Action struct {
	ID       string
	Kind     string // create, update, skip
	Detail   string
	Withheld bool
}

// Report is the dry-run or write summary.
// Claims counts rows stored with commission_text empty because a commission
// or cookie number is not in the source. Those rows are also create or update.
type Report struct {
	Actions                      []Action
	Create, Update, Skip, Claims int
	ByStatus                     map[string]int
	ByTrust                      map[string]int
	// Unmapped lists export program ids that have no taxonomy slug.
	Unmapped []string
}

// Text is the command output. write false prefixes dry-run.
func (r Report) Text(write bool) string {
	var b strings.Builder
	if write {
		b.WriteString("write\n")
	} else {
		b.WriteString("dry-run\n")
	}
	for _, a := range r.Actions {
		fmt.Fprintf(&b, "%s %s %s\n", a.Kind, a.ID, a.Detail)
	}
	fmt.Fprintf(&b, "create=%d update=%d skip=%d claims=%d\n", r.Create, r.Update, r.Skip, r.Claims)
	writeCounts(&b, "status", r.ByStatus)
	writeCounts(&b, "trust", r.ByTrust)
	for _, id := range r.Unmapped {
		fmt.Fprintf(&b, "unmapped %s\n", id)
	}
	b.WriteString("claims counts rows stored with empty commission_text and commission_source set; those rows are included in create or update\n")
	return b.String()
}

// Rejected counts expansion rows the parser or the category check refused.
func (r Report) Rejected() int {
	n := 0
	for _, action := range r.Actions {
		if action.Kind == "reject" {
			n++
		}
	}
	return n
}

func writeCounts(b *strings.Builder, label string, counts map[string]int) {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		fmt.Fprintf(b, "%s %s=%d\n", label, key, counts[key])
	}
}

// ApplySources imports the export and expansion rows. categories maps an
// export program id to a taxonomy slug. A nil map leaves every category
// empty and reports nothing as unmapped. Expansion rows whose brand domain
// is already on an export row are skipped. write false only reads.
func ApplySources(ctx context.Context, db *database.DB, export, expansion []Program, categories map[string]string, write bool) (Report, error) {
	return applySources(ctx, db.Pool, export, expansion, categories, write)
}

func applySources(ctx context.Context, q catalogDB, export, expansion []Program, categories map[string]string, write bool) (Report, error) {
	stored, extra := prepareImport(export, expansion, categories)
	report, err := applyOn(ctx, q, stored, write)
	if err != nil {
		return report, err
	}
	report.Actions = append(extra.Actions, report.Actions...)
	report.Skip += extra.Skip
	report.Unmapped = extra.Unmapped
	return report, nil
}

// prepareImport assigns taxonomy slugs and drops expansion rows that repeat
// an export brand host. The host comes from brand_domain, then fonte, then
// apply_url, with a leading www. removed. Rejected expansion rows are not
// included; the parser reports those before this runs.
func prepareImport(export, expansion []Program, categories map[string]string) ([]Program, Report) {
	extra := Report{ByStatus: map[string]int{}, ByTrust: map[string]int{}}
	domains := map[string]struct{}{}
	stored := make([]Program, 0, len(export)+len(expansion))
	for _, p := range export {
		if h := CatalogHost(p); h != "" {
			domains[h] = struct{}{}
		}
		if categories != nil && !blocked(p) {
			slug := categories[strings.TrimSpace(p.ID)]
			if catalogtax.Known(slug) {
				p.Taxonomy = slug
			} else {
				extra.Unmapped = append(extra.Unmapped, strings.TrimSpace(p.ID))
			}
		}
		stored = append(stored, p)
	}
	for _, p := range expansion {
		if h := CatalogHost(p); h != "" {
			if _, taken := domains[h]; taken {
				extra.Actions = append(extra.Actions, Action{ID: p.ID, Kind: "skip", Detail: "brand domain already in the export"})
				extra.Skip++
				continue
			}
		}
		if !catalogtax.Known(p.Taxonomy) {
			extra.Actions = append(extra.Actions, Action{ID: p.ID, Kind: "reject", Detail: "category"})
			continue
		}
		stored = append(stored, p)
	}
	return stored, extra
}

func blocked(p Program) bool {
	_, _, blocked := blockReason(p)
	return blocked
}

// Apply plans every program. write false only reads. A second write creates
// no new offer rows: seed_program_id is the key. A claims mismatch stores the
// row with the commission text withheld.
func Apply(ctx context.Context, db *database.DB, programs []Program, write bool) (Report, error) {
	return applyOn(ctx, db.Pool, programs, write)
}

func applyOn(ctx context.Context, q catalogDB, programs []Program, write bool) (Report, error) {
	report := Report{ByStatus: map[string]int{}, ByTrust: map[string]int{}}
	var makerID string
	if write {
		id, err := ensureCatalogMaker(ctx, q)
		if err != nil {
			return report, err
		}
		makerID = id
	}
	for _, p := range programs {
		action, err := planOne(ctx, q, makerID, p, write)
		if err != nil {
			return report, err
		}
		report.Actions = append(report.Actions, action)
		status := strings.ToLower(strings.TrimSpace(p.Status))
		if status == "" {
			status = "(none)"
		}
		report.ByStatus[status]++
		switch action.Kind {
		case "create":
			report.Create++
		case "update":
			report.Update++
		case "skip":
			report.Skip++
		}
		if action.Withheld {
			report.Claims++
		}
		if action.Kind == "create" || action.Kind == "update" {
			report.ByTrust[ListingTrust(p)]++
		}
	}
	return report, nil
}

func planOne(ctx context.Context, q catalogDB, makerID string, p Program, write bool) (Action, error) {
	if kind, detail, blocked := blockReason(p); blocked {
		id := strings.TrimSpace(p.ID)
		if id == "" {
			id = "(missing)"
		}
		return Action{ID: id, Kind: kind, Detail: detail}, nil
	}
	id := strings.TrimSpace(p.ID)
	exists, err := seedExists(ctx, q, id)
	if err != nil {
		return Action{}, err
	}
	kind := "create"
	if exists {
		kind = "update"
	}
	trust := ListingTrust(p)
	_, _, withheld := CommissionStored(p)
	if write {
		if err := upsert(ctx, q, makerID, p); err != nil {
			return Action{}, err
		}
	}
	detail := trust
	if withheld {
		detail = trust + " " + ReasonCommissionNotInSource
	}
	return Action{ID: id, Kind: kind, Detail: detail, Withheld: withheld}, nil
}

func seedExists(ctx context.Context, q catalogDB, programID string) (bool, error) {
	var one int
	err := q.QueryRow(ctx, `SELECT 1 FROM offers WHERE seed_program_id=$1`, programID).Scan(&one)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func ensureCatalogMaker(ctx context.Context, q catalogDB) (string, error) {
	var id string
	err := q.QueryRow(ctx, `SELECT id FROM makers WHERE email=$1`, catalogMakerEmail).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != pgx.ErrNoRows {
		return "", err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	sum := sha256.Sum256(buf)
	hash := hex.EncodeToString(sum[:])
	err = q.QueryRow(ctx, `
INSERT INTO makers (api_key_hash, api_key_prefix, email, name)
VALUES ($1,$2,$3,$4)
RETURNING id`, hash, "seed", catalogMakerEmail, "Allagio catalog").Scan(&id)
	return id, err
}

func upsert(ctx context.Context, q catalogDB, makerID string, p Program) error {
	quote, fonte, withheld := CommissionStored(p)
	text := ""
	if quote != "" && fonte != "" {
		text = quote + " — " + fonte
	} else {
		text = quote
	}
	if withheld {
		quote = ""
		text = ""
	}
	trust := ListingTrust(p)
	referral := ""
	scope := ""
	if trust == TrustJoined {
		referral = strings.TrimSpace(p.ReferralLink)
		scope = "victor"
	}
	name := DisplayName(p)
	category, keywords := catalogtax.PlacementTerms(p.Taxonomy)
	tagline := ""
	if category == "" {
		category, keywords = PublicCopy(p.Category), Keywords(p.Category)
	} else {
		vendor := []rune(firstNonEmpty(PublicCopy(p.Vendor), name))
		if len(vendor) > 80 {
			vendor = vendor[:80]
		}
		tagline = string(vendor) + " — " + category
	}
	website := SourceURL(p)
	landing := cleanURL(strings.TrimSpace(p.ApplyURL))
	if landing == "" {
		landing = website
	}
	checked := Checked(p)
	cookie := CookieDays(p)
	if withheld {
		cookie = 0
	}

	tx, err := q.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var offerID, productID, currentTrust string
	err = tx.QueryRow(ctx, `SELECT id, product_id, listing_trust FROM offers WHERE seed_program_id=$1`, strings.TrimSpace(p.ID)).Scan(&offerID, &productID, &currentTrust)
	if err == pgx.ErrNoRows {
		err = tx.QueryRow(ctx, `
INSERT INTO products (maker_id, name, tagline, website_url, product_type, primary_category, tags, keywords)
VALUES ($1,$2,$3,$4,'software',$5,'{}'::text[],$6)
RETURNING id`, makerID, name, tagline, website, category, keywords).Scan(&productID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
INSERT INTO offers (
    product_id, status, commission_type, commission_value, commission_unit, commission_currency,
    cookie_duration_days, refund_window_days, landing_url, ref_param, terms,
    seed_program_id, listing_trust, source_url, commission_text, commission_source, last_checked,
    apply_url, referral_link, placement_scope, category)
VALUES ($1,'listed','quoted',0,'','USD',$2,0,$3,'via',$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,NULLIF($14,''))`,
			productID, cookie, landing, text, strings.TrimSpace(p.ID), trust, website, quote, fonte, checked, landing, referral, scope, p.Taxonomy)
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}
	if currentTrust == TrustVerified {
		trust = TrustVerified
		scope = ""
		referral = ""
	}
	_, err = tx.Exec(ctx, `
UPDATE products
SET name=$2, tagline=$3, website_url=$4, primary_category=$5, keywords=$6, updated_at=NOW()
WHERE id=$1`, productID, name, tagline, website, category, keywords)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
UPDATE offers
SET status='listed', cookie_duration_days=$2, landing_url=$3, terms=$4,
    listing_trust=$5, source_url=$6, commission_text=$7, commission_source=$8, last_checked=$9,
    apply_url=$10, referral_link=$11, placement_scope=$12, category=NULLIF($13,''), updated_at=NOW()
WHERE id=$1`, offerID, cookie, landing, text, trust, website, quote, fonte, checked, landing, referral, scope, p.Taxonomy)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
