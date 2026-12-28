package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// The kinds of thing an agent can act on.
const (
	ActOnDeal    = "deal"
	ActOnOffer   = "offer"
	ActOnRequest = "request"
	ActOnSpace   = "space"
)

const shownActs = 8

// AgentAct is one step an agent took without asking its owner. TermsHash names
// the terms of a deal at that moment.
type AgentAct struct {
	ID        string
	OwnerID   string
	AgentID   string
	Step      string
	Kind      string
	SubjectID string
	TermsHash string
	Title     string
	CreatedAt time.Time
	UndoneAt  *time.Time
	// Undoable is true while nobody has agreed to what the agent did.
	Undoable bool
}

func recordAgentAct(ctx context.Context, tx pgx.Tx, act AgentAct) error {
	if act.AgentID == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `
INSERT INTO agent_acts(owner_id, agent_id, step, kind, subject_id, terms_hash)
VALUES($1::uuid, $2::uuid, $3, $4, $5, $6)`, act.OwnerID, act.AgentID, act.Step, act.Kind, act.SubjectID, act.TermsHash)
	return err
}

// recordListing notes that something is on show again, or for the first time.
// Earlier steps that listed it can't be undone anymore: undoing them would take
// down the new listing.
func recordListing(ctx context.Context, tx pgx.Tx, act AgentAct) error {
	act.Step = StepList
	if _, err := tx.Exec(ctx, `
UPDATE agent_acts SET replaced_at=NOW()
WHERE owner_id=$1::uuid AND kind=$2 AND subject_id=$3 AND replaced_at IS NULL`, act.OwnerID, act.Kind, act.SubjectID); err != nil {
		return err
	}
	return recordAgentAct(ctx, tx, act)
}

// list runs an update that puts one thing on show, and records it when the
// update found it.
func (d *DB) list(ctx context.Context, act AgentAct, update string, args ...any) (bool, error) {
	listed := false
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, update, args...)
		listed = tag.RowsAffected() == 1
		if err != nil || !listed {
			return err
		}
		return recordListing(ctx, tx, act)
	})
	return listed && err == nil, err
}

// recordListedSpace records a space that others could not find before.
func recordListedSpace(ctx context.Context, tx pgx.Tx, space ORPSpace) error {
	if !space.Listed {
		return nil
	}
	var shown bool
	if err := tx.QueryRow(ctx, `
SELECT EXISTS(SELECT 1 FROM orp_spaces WHERE owner_id=$1::uuid AND id=$2 AND listed)`, space.OwnerID, space.ID).Scan(&shown); err != nil || shown {
		return err
	}
	return recordListing(ctx, tx, AgentAct{OwnerID: space.OwnerID, AgentID: space.AgentID, Kind: ActOnSpace, SubjectID: space.ID})
}

const selectActs = `
SELECT a.id::text, a.owner_id::text, a.agent_id::text, a.step, a.kind, a.subject_id, a.terms_hash,
  COALESCE(d.terms->>'title', o.terms->>'title', r.body->>'title', s.space->>'title', ''), a.created_at, a.undone_at,
  a.undone_at IS NULL AND a.replaced_at IS NULL AND COALESCE(CASE a.kind
    WHEN 'deal' THEN a.step IN ('propose','counter','accept') AND d.terms_hash=a.terms_hash
      AND d.state IN ('proposed','awaiting','pending')
      AND COALESCE(d.waiting->>'step','') NOT IN ('revoke','share')
      AND NOT COALESCE((d.parties->>'live')::boolean, false)
    WHEN 'offer' THEN o.listed AND (o.expires_at IS NULL OR o.expires_at > NOW())
    WHEN 'request' THEN r.closed_at IS NULL AND r.expires_at > NOW()
    WHEN 'space' THEN s.listed AND s.withdrawn_at IS NULL
  END, false)
FROM agent_acts a
LEFT JOIN orp_deals d ON a.kind='deal' AND d.id=a.subject_id
LEFT JOIN orp_offers o ON a.kind='offer' AND o.id=a.subject_id
LEFT JOIN requests r ON a.kind='request' AND r.id=a.subject_id
LEFT JOIN orp_spaces s ON a.kind='space' AND s.id=a.subject_id AND s.owner_id=a.owner_id
WHERE a.owner_id IN (SELECT id FROM owners WHERE ` + inAccount + `)`

func scanAct(row pgx.CollectableRow) (AgentAct, error) {
	var a AgentAct
	err := row.Scan(&a.ID, &a.OwnerID, &a.AgentID, &a.Step, &a.Kind, &a.SubjectID, &a.TermsHash, &a.Title, &a.CreatedAt, &a.UndoneAt, &a.Undoable)
	return a, err
}

// AgentActs returns the latest steps the agents of an account took alone.
func (d *DB) AgentActs(ctx context.Context, ownerID string) ([]AgentAct, error) {
	rows, err := d.Pool.Query(ctx, selectActs+` ORDER BY a.created_at DESC, a.id LIMIT $2`, ownerID, shownActs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanAct)
}

// AgentAct reads one step of the account.
func (d *DB) AgentAct(ctx context.Context, ownerID, id string) (AgentAct, bool, error) {
	rows, err := d.Pool.Query(ctx, selectActs+` AND a.id::text=$2`, ownerID, id)
	if err != nil {
		return AgentAct{}, false, err
	}
	act, err := pgx.CollectExactlyOneRow(rows, scanAct)
	if errors.Is(err, pgx.ErrNoRows) {
		return AgentAct{}, false, nil
	}
	return act, err == nil, err
}

func (d *DB) MarkActUndone(ctx context.Context, id string) error {
	_, err := d.Pool.Exec(ctx, `UPDATE agent_acts SET undone_at=NOW() WHERE id::text=$1`, id)
	return err
}

// WithdrawORPOffer takes a listed offer back. It reports false when the owner
// has no such offer on show.
func (d *DB) WithdrawORPOffer(ctx context.Context, ownerID, id string) (bool, error) {
	tag, err := d.Pool.Exec(ctx, `
UPDATE orp_offers SET listed=false, withdrawn_at=NOW() WHERE owner_id=$1::uuid AND id=$2 AND listed`, ownerID, id)
	return tag.RowsAffected() == 1, err
}
