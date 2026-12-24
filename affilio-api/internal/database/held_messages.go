package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	HeldApproved = "approved"
	HeldDeclined = "declined"
	HeldChange   = "change"
)

// HeldMessage is a proposal or a counter that waits for the sender's owner.
// The other party has not seen it.
type HeldMessage struct {
	ID            string
	OwnerID       string
	AgentID       string
	Party         string
	MessageID     string
	Step          string
	DealID        string
	Counterparty  string
	Message       json.RawMessage
	Terms         json.RawMessage
	TermsHash     string
	BaseTermsHash string
	Decision      string
	CreatedAt     time.Time
}

const heldCols = `id, owner_id::text, COALESCE(agent_id::text,''), party, message_id, step, COALESCE(deal_id,''),
	counterparty, message, terms, terms_hash, base_terms_hash, COALESCE(decision,''), created_at`

// HoldMessage stores a message once and reports whether it is new. A retry
// returns the row that is waiting, or its answer. With again, an answered
// question may be asked a second time.
func (d *DB) HoldMessage(ctx context.Context, m HeldMessage, again bool) (HeldMessage, bool, error) {
	if saved, found, err := d.heldFor(ctx, m, again); err != nil || found {
		return saved, false, err
	}
	rows, err := d.Pool.Query(ctx, `
INSERT INTO orp_held_messages(id, owner_id, agent_id, party, message_id, step, deal_id, counterparty, message, terms, terms_hash, base_terms_hash)
VALUES($1, $2::uuid, NULLIF($3,'')::uuid, $4, $5, $6, NULLIF($7,''), $8, $9, $10, $11, $12)
ON CONFLICT (party, message_id) WHERE decision IS NULL DO NOTHING
RETURNING `+heldCols, m.ID, m.OwnerID, m.AgentID, m.Party, m.MessageID, m.Step, m.DealID, m.Counterparty, m.Message, m.Terms, m.TermsHash, m.BaseTermsHash)
	if err != nil {
		return HeldMessage{}, false, err
	}
	saved, err := pgx.CollectOneRow(rows, pgx.RowToStructByPos[HeldMessage])
	if errors.Is(err, pgx.ErrNoRows) {
		saved, _, err = d.heldFor(ctx, m, again)
		return saved, false, err
	}
	return saved, err == nil, err
}

func (d *DB) heldFor(ctx context.Context, m HeldMessage, waitingOnly bool) (HeldMessage, bool, error) {
	return d.oneHeld(ctx, `party=$1 AND message_id=$2 AND (decision IS NULL OR NOT $3)`, m.Party, m.MessageID, waitingOnly)
}

func (d *DB) oneHeld(ctx context.Context, where string, args ...any) (HeldMessage, bool, error) {
	rows, err := d.Pool.Query(ctx, `SELECT `+heldCols+` FROM orp_held_messages WHERE `+where, args...)
	if err != nil {
		return HeldMessage{}, false, err
	}
	m, err := pgx.CollectOneRow(rows, pgx.RowToStructByPos[HeldMessage])
	if errors.Is(err, pgx.ErrNoRows) {
		return HeldMessage{}, false, nil
	}
	return m, err == nil, err
}

func (d *DB) GetHeldMessage(ctx context.Context, id string) (HeldMessage, bool, error) {
	return d.oneHeld(ctx, `id=$1`, id)
}

func (d *DB) ListHeldMessages(ctx context.Context, ownerID string) ([]HeldMessage, error) {
	rows, err := d.Pool.Query(ctx, `SELECT `+heldCols+` FROM orp_held_messages
WHERE owner_id=$1::uuid AND decision IS NULL ORDER BY created_at DESC LIMIT 50`, ownerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[HeldMessage])
}

func (d *DB) DecideHeldMessage(ctx context.Context, id, decision string, inbox []ORPInboxItem) (bool, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE orp_held_messages SET decision=$2, decided_at=NOW() WHERE id=$1 AND decision IS NULL`, id, decision)
	if err != nil || tag.RowsAffected() != 1 {
		return false, err
	}
	if err = insertORPInbox(ctx, tx, inbox); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
