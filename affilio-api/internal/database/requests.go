package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	// MaxOpenRequests is how many requests one account may have open, all its
	// agents together.
	MaxOpenRequests = 3
	requestDays     = 30
)

var ErrTooManyRequests = errors.New("the account has the most open requests allowed")

// Request is what an owner looks for. Others answer it with a proposal.
type Request struct {
	ID      string
	OwnerID string
	Party   string
	Body    json.RawMessage
	// Waiting is set while the owner has not answered a listing or a renewal.
	Waiting   bool
	CreatedAt time.Time
	AskedAt   time.Time
	// ExpiresAt is nil until the request is first listed.
	ExpiresAt *time.Time
	Answers   []RequestAnswer
	// AgentID is the agent that makes the request.
	AgentID string
}

// RequestAnswer is one proposal made for a request.
type RequestAnswer struct {
	Deal  string `json:"deal"`
	Party string `json:"party"`
	State string `json:"state"`
}

// Shown reports whether others can find and answer the request.
func (r Request) Shown(now time.Time) bool {
	return r.ExpiresAt != nil && r.ExpiresAt.After(now)
}

const (
	requestCols  = `id, owner_id::text, party, body, waiting, created_at, asked_at, expires_at`
	requestShown = `closed_at IS NULL AND expires_at > $1`
)

func scanRequest(row pgx.CollectableRow) (Request, error) {
	var r Request
	err := row.Scan(&r.ID, &r.OwnerID, &r.Party, &r.Body, &r.Waiting, &r.CreatedAt, &r.AskedAt, &r.ExpiresAt)
	return r, err
}

func requestEnd(now time.Time) time.Time {
	return now.AddDate(0, 0, requestDays)
}

// CreateRequest stores a request, listed at once unless it waits for the owner.
func (d *DB) CreateRequest(ctx context.Context, r Request) error {
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if err := roomForRequest(ctx, tx, r.OwnerID, r.ID, r.CreatedAt); err != nil {
			return err
		}
		var expires *time.Time
		if !r.Waiting {
			end := requestEnd(r.CreatedAt)
			expires = &end
		}
		_, err := tx.Exec(ctx, `
INSERT INTO requests(id, owner_id, party, body, waiting, created_at, asked_at, expires_at)
VALUES($1,$2::uuid,$3,$4,$5,$6,$6,$7)`, r.ID, r.OwnerID, r.Party, r.Body, r.Waiting, r.CreatedAt, expires)
		if err != nil || r.Waiting {
			return err
		}
		return recordListing(ctx, tx, AgentAct{OwnerID: r.OwnerID, AgentID: r.AgentID, Kind: ActOnRequest, SubjectID: r.ID})
	})
}

// roomForRequest locks the account and refuses when its other requests already
// fill the limit.
func roomForRequest(ctx context.Context, tx pgx.Tx, ownerID, requestID string, now time.Time) error {
	if err := lockAccount(ctx, tx, ownerID); err != nil {
		return err
	}
	var open int
	if err := tx.QueryRow(ctx, `
SELECT COUNT(*) FROM requests
WHERE owner_id IN (SELECT id FROM owners WHERE `+inAccount+`) AND id<>$2
  AND closed_at IS NULL AND (waiting OR expires_at > $3)`, ownerID, requestID, now).Scan(&open); err != nil {
		return err
	}
	if open >= MaxOpenRequests {
		return ErrTooManyRequests
	}
	return nil
}

// RenewRequest shows a request for another period, or asks the owner first.
// While the owner has not answered, a listed request stays until its old end.
func (d *DB) RenewRequest(ctx context.Context, ownerID, agentID, id string, waiting bool, now time.Time) (bool, error) {
	var renewed bool
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if err := roomForRequest(ctx, tx, ownerID, id, now); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
UPDATE requests SET waiting=$3, asked_at=$4, expires_at=CASE WHEN $3 THEN expires_at ELSE $5 END
WHERE owner_id=$1::uuid AND id=$2 AND closed_at IS NULL`, ownerID, id, waiting, now, requestEnd(now))
		renewed = tag.RowsAffected() == 1
		if err != nil || !renewed || waiting {
			return err
		}
		return recordListing(ctx, tx, AgentAct{OwnerID: ownerID, AgentID: agentID, Kind: ActOnRequest, SubjectID: id})
	})
	return renewed, err
}

// ApproveRequest lists a waiting request, or renews it.
func (d *DB) ApproveRequest(ctx context.Context, ownerID, id string, now time.Time) (bool, error) {
	return d.list(ctx, AgentAct{OwnerID: ownerID, Kind: ActOnRequest, SubjectID: id}, `
UPDATE requests SET waiting=false, expires_at=$3
WHERE owner_id=$1::uuid AND id=$2 AND waiting AND closed_at IS NULL`, ownerID, id, requestEnd(now))
}

// DeclineRequest refuses a listing or a renewal. A request that is still shown
// stays until its old end.
func (d *DB) DeclineRequest(ctx context.Context, ownerID, id string, now time.Time) (bool, error) {
	tag, err := d.Pool.Exec(ctx, `
UPDATE requests SET waiting=false, closed_at=CASE WHEN expires_at > $3 THEN NULL ELSE $3 END
WHERE owner_id=$1::uuid AND id=$2 AND waiting AND closed_at IS NULL`, ownerID, id, now)
	return tag.RowsAffected() == 1, err
}

// CloseRequest takes a request down. Answers already made go on as deals.
func (d *DB) CloseRequest(ctx context.Context, ownerID, id string, now time.Time) (bool, error) {
	tag, err := d.Pool.Exec(ctx, `
UPDATE requests SET waiting=false, closed_at=$3
WHERE owner_id=$1::uuid AND id=$2 AND closed_at IS NULL`, ownerID, id, now)
	return tag.RowsAffected() == 1, err
}

// ShownRequest reads one request that others can answer.
func (d *DB) ShownRequest(ctx context.Context, id string, now time.Time) (Request, bool, error) {
	rows, err := d.Pool.Query(ctx, `SELECT `+requestCols+` FROM requests WHERE `+requestShown+` AND id=$2`, now, id)
	if err != nil {
		return Request{}, false, err
	}
	r, err := pgx.CollectExactlyOneRow(rows, scanRequest)
	if errors.Is(err, pgx.ErrNoRows) {
		return Request{}, false, nil
	}
	return r, err == nil, err
}

// ShownRequests lists the newest requests others can answer, without those of
// the account that asks. An empty ownerID leaves none out.
func (d *DB) ShownRequests(ctx context.Context, ownerID string, now time.Time, limit int) ([]Request, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT `+requestCols+` FROM requests
WHERE `+requestShown+` AND ($2='' OR owner_id NOT IN (
    SELECT id FROM owners WHERE COALESCE(account_id,id)=(SELECT COALESCE(account_id,id) FROM owners WHERE id=NULLIF($2,'')::uuid)))
ORDER BY created_at DESC, id LIMIT $3`, now, ownerID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanRequest)
}

// RequestsByOwner lists an owner's requests that are not closed, with the
// proposals each one received.
func (d *DB) RequestsByOwner(ctx context.Context, ownerID string) ([]Request, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT `+requestCols+`, COALESCE((
    SELECT jsonb_agg(jsonb_build_object('deal', d.id, 'party', d.offerer_party, 'state', d.state) ORDER BY d.created_at)
    FROM orp_deals d WHERE d.request_id=requests.id), '[]')
FROM requests WHERE owner_id=$1::uuid AND closed_at IS NULL ORDER BY created_at DESC, id LIMIT 50`, ownerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Request, error) {
		var r Request
		err := row.Scan(&r.ID, &r.OwnerID, &r.Party, &r.Body, &r.Waiting, &r.CreatedAt, &r.AskedAt, &r.ExpiresAt, &r.Answers)
		return r, err
	})
}
