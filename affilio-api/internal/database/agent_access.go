package database

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	// AgentJoinTTL is how long an agent stays connected before a person takes
	// over its account.
	AgentJoinTTL = 7 * 24 * time.Hour
	// AgentAccessDays is how many days an agent of a person stays connected
	// after it was last used.
	AgentAccessDays = 30
)

// keepAgentConnected moves the end of a used agent's access, at most once a
// day. An agent without a person keeps its first end date.
func (d *DB) keepAgentConnected(ctx context.Context, g *AgentGrant) error {
	if time.Until(g.ExpiresAt) > (AgentAccessDays-1)*24*time.Hour {
		return nil
	}
	rows, err := d.Pool.Query(ctx, `
UPDATE agent_join_tokens t SET expires_at=NOW() + $2 * INTERVAL '1 day'
FROM owners o WHERE o.id=t.owner_id AND t.id=$1::uuid AND t.revoked_at IS NULL AND t.expires_at>NOW() AND `+claimedOwner+`
RETURNING t.expires_at`, g.ID, AgentAccessDays)
	if err != nil {
		return err
	}
	ends, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
	if err == nil && len(ends) == 1 {
		g.ExpiresAt = ends[0]
	}
	return err
}

func connectAgents(ctx context.Context, tx pgx.Tx, ownerID string) error {
	_, err := tx.Exec(ctx, `UPDATE agent_join_tokens SET expires_at=NOW() + $2 * INTERVAL '1 day'
WHERE owner_id=$1::uuid AND revoked_at IS NULL`, ownerID, AgentAccessDays)
	return err
}

// ReconnectAgent lets an agent of the account back in with the key it has. An
// agent that was disconnected stays out.
func (d *DB) ReconnectAgent(ctx context.Context, ownerID, agentID string) (bool, error) {
	tag, err := d.Pool.Exec(ctx, `UPDATE agent_join_tokens SET expires_at=NOW() + $3 * INTERVAL '1 day'
WHERE id=$2::uuid AND owner_id IN (SELECT id FROM owners WHERE `+inAccount+`) AND revoked_at IS NULL`, ownerID, agentID, AgentAccessDays)
	return tag.RowsAffected() == 1, err
}

// DisconnectAgent ends an agent's access for good, whichever way it connected.
func (d *DB) DisconnectAgent(ctx context.Context, ownerID, agentID string) (bool, error) {
	tag, err := d.Pool.Exec(ctx, `UPDATE agent_join_tokens SET revoked_at=NOW()
WHERE id=$2::uuid AND owner_id IN (SELECT id FROM owners WHERE `+inAccount+`) AND revoked_at IS NULL`, ownerID, agentID)
	if err != nil || tag.RowsAffected() == 1 {
		return err == nil, err
	}
	return d.RevokeOwnerGrant(ctx, ownerID, agentID)
}

// PauseOffersWithoutAccess pauses the listings of connected apps whose access
// ended. The link to the app is dropped, so an owner can list them again.
func (d *DB) PauseOffersWithoutAccess(ctx context.Context, now time.Time) (int, error) {
	return pauseOffers(ctx, d.Pool, `g.revoked_at IS NOT NULL OR g.expires_at<=$1`, now)
}

func pauseGrantOffers(ctx context.Context, tx pgx.Tx, grantID string) error {
	_, err := pauseOffers(ctx, tx, `g.id=$1::uuid`, grantID)
	return err
}

func pauseOffers(ctx context.Context, q rowsQuerier, ended string, arg any) (int, error) {
	rows, err := q.Query(ctx, `
WITH bound AS (SELECT o.id, o.status FROM offers o JOIN oauth_grants g ON g.id=o.pause_grant_id WHERE (`+ended+`) FOR UPDATE OF o)
UPDATE offers o SET status=CASE WHEN bound.status='listed' THEN 'paused' ELSE o.status END, pause_grant_id=NULL, updated_at=NOW()
FROM bound WHERE o.id=bound.id
RETURNING bound.status='listed'`, arg)
	if err != nil {
		return 0, err
	}
	listed, err := pgx.CollectRows(rows, pgx.RowTo[bool])
	paused := 0
	for _, was := range listed {
		if was {
			paused++
		}
	}
	return paused, err
}
