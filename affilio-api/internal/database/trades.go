package database

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrSlotTaken is a trade for a slot that already shows another partner.
var ErrSlotTaken = errors.New("slot taken")

// Slot is a labelled place in an owner's app. A trade fills it.
type Slot struct {
	ID        string
	OwnerID   string
	SpaceID   string
	Space     json.RawMessage
	Listed    bool
	EmptiedAt *time.Time
	LoadedAt  *time.Time
}

// Trade is what this host keeps about a deal that fills a slot. The state of
// the work stays in the deal's obligations.
type Trade struct {
	DealID     string
	SlotID     string
	StartedAt  time.Time
	EndedAt    *time.Time
	RemovedAt  *time.Time
	EmptiedAt  *time.Time
	Sides      []TradeSide
	Placements []TradePlacement
	// Disputes are the deal's disputes, and Payouts what a change does to the
	// money that rests on it.
	Disputes []ORPDispute
	Payouts  []PayoutMove
}

type TradeSide struct {
	OwnerID    string
	PausedAt   *time.Time
	ResumedAt  *time.Time
	ValueMinor *int64
	Currency   *string
}

// TradePlacement is one obligation of a trade. Card is set on a slot card and
// empty on a mention. Host is the site both sides agreed on.
type TradePlacement struct {
	Obligation string
	OwnerID    string
	Card       string
	Host       string
	DueAt      time.Time
	Keep       time.Duration
	EndsAt     *time.Time
	SeenAt     *time.Time
	Opens      int64
}

func (t *Trade) Side(ownerID string) *TradeSide {
	for i := range t.Sides {
		if t.Sides[i].OwnerID == ownerID {
			return &t.Sides[i]
		}
	}
	return nil
}

const slotSelect = `
SELECT s.id, s.owner_id::text, s.space_id, sp.space, sp.listed AND sp.withdrawn_at IS NULL, s.emptied_at, s.loaded_at
FROM slots s
JOIN orp_spaces sp ON sp.owner_id=s.owner_id AND sp.id=s.space_id AND sp.space->>'kind'='app.slot'
`

func scanSlot(row pgx.Row) (Slot, error) {
	var s Slot
	err := row.Scan(&s.ID, &s.OwnerID, &s.SpaceID, &s.Space, &s.Listed, &s.EmptiedAt, &s.LoadedAt)
	return s, err
}

func (d *DB) GetSlot(ctx context.Context, id string) (Slot, bool, error) {
	slot, err := scanSlot(d.Pool.QueryRow(ctx, slotSelect+`WHERE s.id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Slot{}, false, nil
	}
	return slot, err == nil, err
}

func (d *DB) SlotForSpace(ctx context.Context, ownerID, spaceID string) (Slot, bool, error) {
	slot, err := scanSlot(d.Pool.QueryRow(ctx, slotSelect+`WHERE s.owner_id=$1::uuid AND s.space_id=$2`, ownerID, spaceID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Slot{}, false, nil
	}
	return slot, err == nil, err
}

func (d *DB) ListSlots(ctx context.Context, ownerID string) ([]Slot, error) {
	rows, err := d.Pool.Query(ctx, slotSelect+`WHERE s.owner_id=$1::uuid AND sp.withdrawn_at IS NULL ORDER BY s.created_at, s.id`, ownerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Slot, error) { return scanSlot(row) })
}

func (d *DB) SetSlotEmpty(ctx context.Context, ownerID, id string, empty bool, now time.Time) (bool, error) {
	tag, err := d.Pool.Exec(ctx, `
UPDATE slots SET emptied_at = CASE WHEN $3 THEN COALESCE(emptied_at, $4) END
WHERE id=$1 AND owner_id=$2::uuid`, id, ownerID, empty, now)
	return tag.RowsAffected() == 1, err
}

// NoteSlotLoaded keeps the hour in which the owner's app last asked for the
// slot. It stores nothing about who opened the app.
func (d *DB) NoteSlotLoaded(ctx context.Context, id string, now time.Time) error {
	_, err := d.Pool.Exec(ctx, `
UPDATE slots SET loaded_at=$2 WHERE id=$1 AND (loaded_at IS NULL OR loaded_at < $2::timestamptz - INTERVAL '1 hour')`, id, now)
	return err
}

func ensureSlot(ctx context.Context, tx pgx.Tx, space ORPSpace) error {
	_, err := tx.Exec(ctx, `
INSERT INTO slots(owner_id, space_id) SELECT $1::uuid, $2 WHERE $3::jsonb->>'kind'='app.slot'
ON CONFLICT (owner_id, space_id) DO NOTHING`, space.OwnerID, space.ID, space.Space)
	return err
}

// holdsSlot is true for a running trade that still has a card to show at $2.
const holdsSlot = `t.freed_at IS NULL AND d.state IN ('active','awaiting','disputed') AND EXISTS (
    SELECT 1 FROM trade_placements p
    WHERE p.deal_id=t.deal_id AND p.card IS NOT NULL AND (p.ends_at IS NULL OR p.ends_at > $2::timestamptz))`

func startTrade(ctx context.Context, tx pgx.Tx, trade Trade, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE trades t SET freed_at=$2 FROM orp_deals d
WHERE d.id=t.deal_id AND t.slot_id=$1 AND t.freed_at IS NULL AND NOT (`+holdsSlot+`)`, trade.SlotID, now); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO trades(deal_id, slot_id, started_at) VALUES($1,$2,$3)`, trade.DealID, trade.SlotID, trade.StartedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "trades_one_partner" {
		return ErrSlotTaken
	}
	if err != nil {
		return err
	}
	for _, side := range trade.Sides {
		if _, err := tx.Exec(ctx, `INSERT INTO trade_sides(deal_id, owner_id) VALUES($1,$2::uuid)`, trade.DealID, side.OwnerID); err != nil {
			return err
		}
	}
	for i, p := range trade.Placements {
		if _, err := tx.Exec(ctx, `
INSERT INTO trade_placements(deal_id, obligation_id, owner_id, position, card, page_host, due_at, keep_seconds)
VALUES($1,$2,$3::uuid,$4,NULLIF($5,''),$6,$7,$8)`, trade.DealID, p.Obligation, p.OwnerID, i, p.Card, p.Host, p.DueAt, int64(p.Keep/time.Second)); err != nil {
			return err
		}
	}
	return nil
}

type tradeQuery interface {
	rowQuery
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func loadTrade(ctx context.Context, q tradeQuery, dealID string) (*Trade, error) {
	t := &Trade{DealID: dealID}
	err := q.QueryRow(ctx, `
SELECT t.slot_id, t.started_at, t.ended_at, t.removed_at,
       CASE WHEN sp.id IS NULL THEN t.started_at ELSE COALESCE(s.emptied_at, sp.withdrawn_at) END
FROM trades t JOIN slots s ON s.id=t.slot_id
LEFT JOIN orp_spaces sp ON sp.owner_id=s.owner_id AND sp.id=s.space_id AND sp.space->>'kind'='app.slot'
WHERE t.deal_id=$1`, dealID).Scan(&t.SlotID, &t.StartedAt, &t.EndedAt, &t.RemovedAt, &t.EmptiedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `SELECT owner_id::text, paused_at, resumed_at, value_minor, currency FROM trade_sides WHERE deal_id=$1`, dealID)
	if err != nil {
		return nil, err
	}
	if t.Sides, err = pgx.CollectRows(rows, pgx.RowToStructByPos[TradeSide]); err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `
SELECT obligation_id, owner_id::text, COALESCE(card,''), page_host, due_at, keep_seconds, ends_at, seen_at, opens
FROM trade_placements WHERE deal_id=$1 ORDER BY position`, dealID)
	if err != nil {
		return nil, err
	}
	t.Placements, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (TradePlacement, error) {
		var p TradePlacement
		var keep int64
		err := row.Scan(&p.Obligation, &p.OwnerID, &p.Card, &p.Host, &p.DueAt, &keep, &p.EndsAt, &p.SeenAt, &p.Opens)
		p.Keep = time.Duration(keep) * time.Second
		return p, err
	})
	return t, err
}

// GetTrade reads the trade of one deal, or nil when the deal fills no slot.
func (d *DB) GetTrade(ctx context.Context, dealID string) (*Trade, error) {
	return loadTrade(ctx, d.Pool, dealID)
}

// TradeInSlot names the deal that holds a slot now.
func (d *DB) TradeInSlot(ctx context.Context, slotID string) (string, bool, error) {
	var id string
	err := d.Pool.QueryRow(ctx, `
SELECT t.deal_id FROM trades t JOIN orp_deals d ON d.id=t.deal_id
WHERE t.slot_id=$1 AND t.freed_at IS NULL AND d.state IN ('active','awaiting','disputed')`, slotID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
}

// SlotFree reports whether a new trade may take the slot.
func (d *DB) SlotFree(ctx context.Context, slotID string, now time.Time) (bool, error) {
	var free bool
	err := d.Pool.QueryRow(ctx, `
SELECT NOT EXISTS (SELECT 1 FROM trades t JOIN orp_deals d ON d.id=t.deal_id WHERE t.slot_id=$1 AND `+holdsSlot+`)`, slotID, now).Scan(&free)
	return free, err
}

func (d *DB) ListOpenTrades(ctx context.Context) ([]string, error) {
	rows, err := d.Pool.Query(ctx, `SELECT deal_id FROM trades WHERE ended_at IS NULL ORDER BY started_at, deal_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// ListTradeDeals lists the owner's deals that are or may become trades,
// newest first.
func (d *DB) ListTradeDeals(ctx context.Context, ownerID string) ([]string, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT d.id FROM orp_deals d
WHERE d.parties IS NULL AND (d.offerer_owner=$1::uuid OR d.acceptor_owner=$1::uuid)
  AND (d.state IN ('proposed','awaiting') OR EXISTS (SELECT 1 FROM trades t WHERE t.deal_id=d.id))
ORDER BY d.created_at DESC, d.id LIMIT 200`, ownerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (d *DB) HasTraded(ctx context.Context, ownerID string) (bool, error) {
	var traded bool
	err := d.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM trade_sides WHERE owner_id=$1::uuid)`, ownerID).Scan(&traded)
	return traded, err
}

func (d *DB) SetTradeValue(ctx context.Context, dealID, ownerID string, amountMinor int64, currency string) (bool, error) {
	tag, err := d.Pool.Exec(ctx, `
UPDATE trade_sides SET value_minor=$3, currency=$4 WHERE deal_id=$1 AND owner_id=$2::uuid`, dealID, ownerID, amountMinor, currency)
	return tag.RowsAffected() == 1, err
}

// CountCardOpen adds one opened card and returns the deal it belongs to. A
// card keeps opening its page after the trade ends.
func (d *DB) CountCardOpen(ctx context.Context, slotID, card string, count bool) (dealID, obligation string, err error) {
	err = d.Pool.QueryRow(ctx, `
UPDATE trade_placements p SET opens = opens + CASE WHEN $3 AND t.ended_at IS NULL THEN 1 ELSE 0 END
FROM trades t WHERE t.deal_id=p.deal_id AND t.slot_id=$1 AND p.card=$2
RETURNING p.deal_id, p.obligation_id`, slotID, card, count).Scan(&dealID, &obligation)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	return dealID, obligation, err
}

// ChangeTrade locks one deal and its trade, lets change edit both, and stores
// the result with the messages change returns.
func (d *DB) ChangeTrade(ctx context.Context, dealID string, change func(*ORPDeal, *Trade) ([]ORPInboxItem, error)) error {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	deal, err := scanORPDealRow(tx.QueryRow(ctx, `SELECT `+orpDealSelect+` FROM orp_deals WHERE id=$1 FOR UPDATE`, dealID))
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrORPState
	}
	if err != nil {
		return err
	}
	trade, err := loadTrade(ctx, tx, dealID)
	if err != nil {
		return err
	}
	if trade == nil {
		return ErrORPState
	}
	if trade.Disputes, err = loadDisputes(ctx, tx, dealID); err != nil {
		return err
	}
	before := deal
	kept := slices.Clone(trade.Placements)
	inbox, err := change(&deal, trade)
	if err != nil {
		return err
	}
	if deal.State != before.State || !bytes.Equal(deal.Obligations, before.Obligations) || !deal.UpdatedAt.Equal(before.UpdatedAt) {
		if _, err := tx.Exec(ctx, `
UPDATE orp_deals SET state=$2, waiting=$3, obligations=$4, updated_at=$5 WHERE id=$1`,
			deal.ID, deal.State, nullJSON(deal.Waiting), JSONList(deal.Obligations), deal.UpdatedAt); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE trades SET ended_at=$2 WHERE deal_id=$1`, dealID, trade.EndedAt); err != nil {
		return err
	}
	if err := saveDisputes(ctx, tx, dealID, trade.Disputes); err != nil {
		return err
	}
	if err := movePayouts(ctx, tx, dealID, trade.Payouts, deal.UpdatedAt); err != nil {
		return err
	}
	for _, side := range trade.Sides {
		if _, err := tx.Exec(ctx, `UPDATE trade_sides SET paused_at=$3, resumed_at=$4 WHERE deal_id=$1 AND owner_id=$2::uuid`, dealID, side.OwnerID, side.PausedAt, side.ResumedAt); err != nil {
			return err
		}
	}
	for i, p := range trade.Placements {
		if p == kept[i] {
			continue
		}
		if _, err := tx.Exec(ctx, `
UPDATE trade_placements SET due_at=$3, keep_seconds=$4, ends_at=$5, seen_at=$6 WHERE deal_id=$1 AND obligation_id=$2`,
			dealID, p.Obligation, p.DueAt, int64(p.Keep/time.Second), p.EndsAt, p.SeenAt); err != nil {
			return err
		}
	}
	if err := insertORPInbox(ctx, tx, inbox); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
