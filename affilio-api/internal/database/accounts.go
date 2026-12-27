package database

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
)

// inAccount is true for every owner row in the account of owner $1. A person
// signs in to one row, and each agent they took over keeps its own.
const inAccount = `COALESCE(account_id,id)=(SELECT COALESCE(account_id,id) FROM owners WHERE id=$1::uuid)`

// AccountOwners lists the owner rows one person holds, the one they sign in to
// first. Every row carries that person's sign-in.
func (d *DB) AccountOwners(ctx context.Context, ownerID string) ([]Owner, error) {
	return accountOwners(ctx, d.Pool, ownerID)
}

type rowsQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func accountOwners(ctx context.Context, q rowsQuerier, ownerID string) ([]Owner, error) {
	rows, err := q.Query(ctx, `
SELECT o.id::text, h.issuer, h.subject, h.email, o.name, COALESCE(o.site_id::text,''), COALESCE(o.maker_id::text,'')
FROM owners o JOIN owners h ON h.id=COALESCE(o.account_id,o.id)
WHERE h.id=(SELECT COALESCE(account_id,id) FROM owners WHERE id=$1::uuid)
ORDER BY o.account_id IS NOT NULL, o.human_login_at, o.id`, ownerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Owner, error) {
		var o Owner
		err := row.Scan(&o.ID, &o.Issuer, &o.Subject, &o.Email, &o.Name, &o.SiteID, &o.MakerID)
		return o, err
	})
}

// eachAccountOwner runs save for every owner row of the account at once.
func (d *DB) eachAccountOwner(ctx context.Context, ownerID string, save func(pgx.Tx, Owner) error) error {
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if err := lockAccount(ctx, tx, ownerID); err != nil {
			return err
		}
		owners, err := accountOwners(ctx, tx, ownerID)
		if err != nil {
			return err
		}
		for _, o := range owners {
			if err := save(tx, o); err != nil {
				return err
			}
		}
		return nil
	})
}

// lockAccount keeps an agent from joining the account while its general
// choices change.
func lockAccount(ctx context.Context, tx pgx.Tx, ownerID string) error {
	_, err := tx.Exec(ctx, `
SELECT 1 FROM owners WHERE id=(SELECT COALESCE(account_id,id) FROM owners WHERE id=$1::uuid) FOR NO KEY UPDATE`, ownerID)
	return err
}

// HoldsAnother reports whether the person who holds an owner row also holds a
// different one of these.
func (d *DB) HoldsAnother(ctx context.Context, ownerID string, others []string) (bool, error) {
	others = slices.DeleteFunc(slices.Clone(others), func(id string) bool { return id == "" || id == ownerID })
	if len(others) == 0 {
		return false, nil
	}
	var held bool
	err := d.Pool.QueryRow(ctx, `
SELECT EXISTS(SELECT 1 FROM owners WHERE id = ANY($2::uuid[]) AND `+inAccount+`)`, ownerID, others).Scan(&held)
	return held, err
}

// SwitchOwnerSession points a session at another owner row of the same
// account.
func (d *DB) SwitchOwnerSession(ctx context.Context, tokenHash, ownerID string) (bool, error) {
	tag, err := d.Pool.Exec(ctx, `
UPDATE owner_sessions SET owner_id=o.id FROM owners o
WHERE token_hash=$2 AND expires_at>NOW() AND o.id::text=$1
  AND COALESCE(o.account_id,o.id)=(SELECT COALESCE(account_id,id) FROM owners WHERE id=owner_sessions.owner_id)`, ownerID, tokenHash)
	return tag.RowsAffected() == 1, err
}

// joinAccount adds an agent's owner row to the person's account. The row keeps
// its party, deals and agents, and follows the account's general choices.
func joinAccount(ctx context.Context, tx pgx.Tx, headID, agentID string) error {
	if _, err := tx.Exec(ctx, `
UPDATE owners o SET account_id=h.id, email=h.email FROM owners h WHERE o.id=$2::uuid AND h.id=$1::uuid`, headID, agentID); err != nil {
		return err
	}
	if err := moveDirectoryEntries(ctx, tx, headID, agentID, headID); err != nil {
		return err
	}
	var headSite, agentSite string
	if err := tx.QueryRow(ctx, `
SELECT COALESCE(h.site_id::text,''), COALESCE(o.site_id::text,'') FROM owners o, owners h
WHERE o.id=$2::uuid AND h.id=$1::uuid`, headID, agentID).Scan(&headSite, &agentSite); err != nil {
		return err
	}
	modes, err := loadStepModes(ctx, tx, headID, headSite)
	if err != nil {
		return err
	}
	if err = saveOwnerStepModes(ctx, tx, agentID, agentSite, modes); err != nil {
		return err
	}
	limits, paused, err := generalPermissions(ctx, tx, headID)
	if err != nil {
		return err
	}
	if err = saveGeneralLimits(ctx, tx, agentID, limits); err != nil {
		return err
	}
	return saveAgentsPaused(ctx, tx, agentID, paused)
}
