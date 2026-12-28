package database

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// DealPage is the public page of one finished deal (DL13 to DL20). Page is the
// content both owners said yes to, kept as they read it.
type DealPage struct {
	DealID        string
	Slug          string
	Page          json.RawMessage
	ConfirmedHash string
	ConfirmedAt   *time.Time
	Refusal       string
	PublishedAt   *time.Time
	TakenDownAt   *time.Time
	TakenDownBy   string
	Sides         []DealPageSide
	// Names is what a new address is made of. It is not stored.
	Names string
}

// DealPageSide is what one owner wrote. YesHash names the content of their yes.
// A yes that a later change cleared keeps its date and loses its hash.
type DealPageSide struct {
	OwnerID   string
	Name      string
	Website   string
	Comment   string
	HidePrice bool
	YesHash   string
	YesAt     *time.Time
}

func (p *DealPage) Side(ownerID string) DealPageSide {
	if i := slices.IndexFunc(p.Sides, func(s DealPageSide) bool { return s.OwnerID == ownerID }); i >= 0 {
		return p.Sides[i]
	}
	return DealPageSide{OwnerID: ownerID}
}

func (p *DealPage) SetSide(side DealPageSide) {
	if i := slices.IndexFunc(p.Sides, func(s DealPageSide) bool { return s.OwnerID == side.OwnerID }); i >= 0 {
		p.Sides[i] = side
		return
	}
	p.Sides = append(p.Sides, side)
}

// AgreedOn reports whether two owners said yes to exactly this content.
func (p *DealPage) AgreedOn(hash string) bool {
	return hash != "" && len(p.Sides) == 2 && p.Sides[0].YesHash == hash && p.Sides[1].YesHash == hash
}

// Live reports whether everyone can read the page.
func (p *DealPage) Live() bool {
	return p.PublishedAt != nil && p.AgreedOn(p.ConfirmedHash)
}

// PublishedDeal is a page everyone can read, with the current record of its work.
type PublishedDeal struct {
	Slug        string
	Page        json.RawMessage
	PublishedAt time.Time
	ConfirmedAt time.Time
	Obligations json.RawMessage
}

const dealPageColumns = `p.deal_id, COALESCE(p.slug,''), p.page, p.confirmed_hash, p.confirmed_at, p.refusal, p.published_at,
  p.taken_down_at, COALESCE(p.taken_down_by::text,'')`

const dealPagesAgreed = ` = (SELECT COUNT(*) FROM deal_page_sides s WHERE s.deal_id=p.deal_id AND s.yes_hash<>'' AND s.yes_hash=p.confirmed_hash)`

const publishedDealPages = `
SELECT p.slug, p.page, p.published_at, p.confirmed_at, x.obligations
FROM deal_pages p JOIN orp_deals x ON x.id=p.deal_id
WHERE p.published_at IS NOT NULL AND 2` + dealPagesAgreed + `
  AND p.deal_id IN (SELECT d.id FROM ` + publicDeals + `)`

func scanDealPage(row pgx.CollectableRow) (DealPage, error) {
	var p DealPage
	err := row.Scan(&p.DealID, &p.Slug, &p.Page, &p.ConfirmedHash, &p.ConfirmedAt, &p.Refusal, &p.PublishedAt, &p.TakenDownAt, &p.TakenDownBy)
	return p, err
}

func loadDealPage(ctx context.Context, q tradeQuery, dealID, lock string) (DealPage, error) {
	rows, err := q.Query(ctx, `SELECT `+dealPageColumns+` FROM deal_pages p WHERE p.deal_id=$1`+lock, dealID)
	if err != nil {
		return DealPage{}, err
	}
	page, err := pgx.CollectExactlyOneRow(rows, scanDealPage)
	if errors.Is(err, pgx.ErrNoRows) {
		return DealPage{DealID: dealID}, nil
	}
	if err != nil {
		return page, err
	}
	rows, err = q.Query(ctx, `
SELECT owner_id::text, name, website, comment, hide_price, yes_hash, yes_at
FROM deal_page_sides WHERE deal_id=$1 ORDER BY owner_id`, dealID)
	if err != nil {
		return page, err
	}
	page.Sides, err = pgx.CollectRows(rows, pgx.RowToStructByPos[DealPageSide])
	return page, err
}

// DealPage reads the page of a deal. A deal without one gives an empty page.
func (d *DB) DealPage(ctx context.Context, dealID string) (DealPage, error) {
	return loadDealPage(ctx, d.Pool, dealID, "")
}

// ChangeDealPage lets change work on the page while nobody else can, and keeps
// the result unless change fails.
func (d *DB) ChangeDealPage(ctx context.Context, dealID string, change func(*DealPage) error) (DealPage, error) {
	var page DealPage
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO deal_pages(deal_id) VALUES($1) ON CONFLICT DO NOTHING`, dealID); err != nil {
			return err
		}
		var err error
		if page, err = loadDealPage(ctx, tx, dealID, " FOR UPDATE"); err != nil {
			return err
		}
		if err = change(&page); err != nil {
			return err
		}
		if page.Slug, err = dealPageSlug(ctx, tx, page); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `
UPDATE deal_pages SET slug=NULLIF($2,''), page=$3, confirmed_hash=$4, confirmed_at=$5, refusal=$6, published_at=$7,
  taken_down_at=$8, taken_down_by=NULLIF($9,'')::uuid
WHERE deal_id=$1`, dealID, page.Slug, nullJSON(page.Page), page.ConfirmedHash, page.ConfirmedAt, page.Refusal, page.PublishedAt,
			page.TakenDownAt, page.TakenDownBy); err != nil {
			return err
		}
		for _, side := range page.Sides {
			if _, err = tx.Exec(ctx, `
INSERT INTO deal_page_sides(deal_id, owner_id, name, website, comment, hide_price, yes_hash, yes_at)
VALUES($1,$2::uuid,$3,$4,$5,$6,$7,$8)
ON CONFLICT (deal_id, owner_id) DO UPDATE SET name=EXCLUDED.name, website=EXCLUDED.website, comment=EXCLUDED.comment,
  hide_price=EXCLUDED.hide_price, yes_hash=EXCLUDED.yes_hash, yes_at=EXCLUDED.yes_at`,
				dealID, side.OwnerID, side.Name, side.Website, side.Comment, side.HidePrice, side.YesHash, side.YesAt); err != nil {
				return err
			}
		}
		return nil
	})
	return page, err
}

// dealPageSlug gives a page its address when it goes public, and frees it when
// the page goes down.
func dealPageSlug(ctx context.Context, tx pgx.Tx, page DealPage) (string, error) {
	if !page.Live() {
		return "", nil
	}
	if page.Slug != "" {
		return page.Slug, nil
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('deal_pages'))`); err != nil {
		return "", err
	}
	return firstFreeSlug(slugOf(page.Names, "deal"), func(slug string) (taken bool, err error) {
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM deal_pages WHERE slug=$1)`, slug).Scan(&taken)
		return taken, err
	})
}

// FirstProofs gives the time each obligation of a deal was first proved, after
// the last time both sides agreed to do it again. A later look replaces that
// time on the deal itself.
func (d *DB) FirstProofs(ctx context.Context, dealID string) (map[string]time.Time, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT o->>'id', MIN((i.message->'body'->>'at')::timestamptz)
FROM orp_deals d CROSS JOIN jsonb_array_elements(d.obligations) o
JOIN orp_inbox i ON i.message->>'deal'=d.id AND i.message->>'type'='receipt'
  AND i.message->'body'->>'obligation'=o->>'id' AND i.message->'body'->>'result'='verified'
  AND (i.message->'body'->>'at')::timestamptz >= COALESCE((o->>'again_at')::timestamptz, '-infinity')
WHERE d.id=$1
GROUP BY 1`, dealID)
	if err != nil {
		return nil, err
	}
	proofs := map[string]time.Time{}
	var obligation string
	var at time.Time
	_, err = pgx.ForEachRow(rows, []any{&obligation, &at}, func() error {
		proofs[obligation] = at
		return nil
	})
	return proofs, err
}

// CountsInPublic reports whether a deal is between two accounts, with a person
// behind each, and no test (PV09).
func (d *DB) CountsInPublic(ctx context.Context, dealID string) (bool, error) {
	var counts bool
	err := d.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM `+publicDeals+` AND d.id=$1)`, dealID).Scan(&counts)
	return counts, err
}

// PublishedDeals returns the newest published deals, and how many there are.
func (d *DB) PublishedDeals(ctx context.Context, limit int) ([]PublishedDeal, int, error) {
	var total int
	if err := d.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM (`+publishedDealPages+`) published`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := d.Pool.Query(ctx, publishedDealPages+` ORDER BY p.published_at DESC, p.slug LIMIT $1`, limit)
	if err != nil {
		return nil, 0, err
	}
	deals, err := pgx.CollectRows(rows, pgx.RowToStructByPos[PublishedDeal])
	return deals, total, err
}

func (d *DB) PublishedDeal(ctx context.Context, slug string) (PublishedDeal, error) {
	rows, err := d.Pool.Query(ctx, publishedDealPages+` AND p.slug=$1`, slug)
	if err != nil {
		return PublishedDeal{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[PublishedDeal])
}

// DealPagesToConfirm lists the deals whose owners both said yes to the same
// page, and that wait for a person at Allagio (DL15).
func (d *DB) DealPagesToConfirm(ctx context.Context) ([]string, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT p.deal_id FROM deal_pages p JOIN deal_page_sides s ON s.deal_id=p.deal_id AND s.yes_hash<>''
WHERE p.published_at IS NULL
GROUP BY p.deal_id HAVING COUNT(*)=2 AND COUNT(DISTINCT s.yes_hash)=1
ORDER BY MAX(s.yes_at)`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// OwnerEmail is the address of the person who heads the owner's account.
func (d *DB) OwnerEmail(ctx context.Context, ownerID string) (string, error) {
	var email string
	err := d.Pool.QueryRow(ctx, `
SELECT COALESCE(h.email,'') FROM owners o JOIN owners h ON h.id=COALESCE(o.account_id,o.id) WHERE o.id=$1::uuid`, ownerID).Scan(&email)
	return email, err
}
