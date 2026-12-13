package database

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type ORPClientIdentity struct {
	OwnerID   string
	IPHash    string
	AgentHash string
}

func saveORPIdentity(ctx context.Context, tx pgx.Tx, ownerID string, identity ORPClientIdentity) error {
	_, err := tx.Exec(ctx, `
UPDATE owners SET
    orp_token_lineage = COALESCE(orp_token_lineage, (
        SELECT COALESCE(orp_token_lineage, id) FROM owners WHERE id=NULLIF($2,'')::uuid
    ), id),
    orp_signup_ip_hash = COALESCE(orp_signup_ip_hash, NULLIF($3,'')),
    orp_agent_hash = COALESCE(orp_agent_hash, NULLIF($4,''))
WHERE id=$1`, ownerID, identity.OwnerID, identity.IPHash, identity.AgentHash)
	return err
}

func (d *DB) ORPPartiesShareActor(ctx context.Context, owners []string) (bool, error) {
	if !d.ORPTestMode || len(owners) < 2 {
		return false, nil
	}
	var matched bool
	err := d.Pool.QueryRow(ctx, `
SELECT EXISTS (
    SELECT 1 FROM unnest($1::text[]) WITH ORDINALITY AS a(id, n)
    JOIN unnest($1::text[]) WITH ORDINALITY AS b(id, n) ON a.n < b.n
    WHERE orp_same_actor(NULLIF(a.id,'')::uuid, NULLIF(b.id,'')::uuid)
)`, owners).Scan(&matched)
	return matched, err
}

// Apply the same rule in the write statement, including worker-driven state
// changes and payouts minted before the test-mode guard existed.
func (d *DB) orpIndependentPayout() string {
	if d.ORPTestMode {
		return " AND NOT orp_same_actor(payer_owner, payee_owner)"
	}
	return ""
}
