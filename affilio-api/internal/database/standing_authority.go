package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrStandingApprovalRequired = errors.New("standing authority unavailable")

type StandingPolicy struct {
	ID             string     `json:"id"`
	Version        int64      `json:"version"`
	AgentGrantID   string     `json:"agent_grant_id"`
	Steps          []string   `json:"steps"`
	Categories     []string   `json:"allowed_categories"`
	Currency       string     `json:"currency"`
	PerDealMinor   int64      `json:"max_per_deal_minor"`
	PeriodCapMinor int64      `json:"period_cap_minor"`
	Period         string     `json:"period"`
	ExpiresAt      time.Time  `json:"expires_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
}

const standingPolicyCols = `id::text, version, agent_grant_id::text, steps, allowed_categories,
	currency, max_per_deal_minor, period_cap_minor, period, expires_at, revoked_at`

func scanStandingPolicy(row pgx.Row, p *StandingPolicy) error {
	return row.Scan(&p.ID, &p.Version, &p.AgentGrantID, &p.Steps, &p.Categories, &p.Currency,
		&p.PerDealMinor, &p.PeriodCapMinor, &p.Period, &p.ExpiresAt, &p.RevokedAt)
}

// lockAgentGrant returns when the access of a joined agent or of an app with
// the deals scope ends. The lock keeps a revocation out until the caller ends.
func lockAgentGrant(ctx context.Context, tx pgx.Tx, grantID, ownerID string) (time.Time, error) {
	var expires time.Time
	err := tx.QueryRow(ctx, `
SELECT expires_at FROM agent_join_tokens
WHERE id=$1::uuid AND owner_id=$2::uuid AND revoked_at IS NULL
FOR UPDATE`, grantID, ownerID).Scan(&expires)
	if !errors.Is(err, pgx.ErrNoRows) {
		return expires, err
	}
	err = tx.QueryRow(ctx, `
SELECT g.expires_at FROM oauth_grants g JOIN owners o ON o.id=g.owner_id
WHERE g.id=$1::uuid AND g.owner_id=$2::uuid AND g.revoked_at IS NULL
  AND $3=ANY(string_to_array(g.scope, ' ')) AND `+ownerMakerActive+`
FOR UPDATE OF g`, grantID, ownerID, DealsScope).Scan(&expires)
	return expires, err
}

func (d *DB) CreateStandingPolicy(ctx context.Context, owner string, p *StandingPolicy) error {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	grantExpiry, err := lockAgentGrant(ctx, tx, p.AgentGrantID, owner)
	if err != nil {
		return err
	}
	if p.ExpiresAt.After(grantExpiry) || !p.ExpiresAt.After(time.Now()) {
		return pgx.ErrNoRows
	}
	err = scanStandingPolicy(tx.QueryRow(ctx, `
INSERT INTO standing_authority_policies
	(version, agent_grant_id, owner_id, steps, allowed_categories, currency,
	 max_per_deal_minor, period_cap_minor, period, expires_at)
VALUES (
	(SELECT COALESCE(MAX(version), 0) + 1 FROM standing_authority_policies WHERE agent_grant_id=$1::uuid),
	$1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8,$9)
RETURNING `+standingPolicyCols, p.AgentGrantID, owner, p.Steps, p.Categories, p.Currency,
		p.PerDealMinor, p.PeriodCapMinor, p.Period, p.ExpiresAt), p)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (d *DB) ListStandingPolicies(ctx context.Context, owner string) ([]StandingPolicy, error) {
	rows, err := d.Pool.Query(ctx, `SELECT `+standingPolicyCols+`
FROM standing_authority_policies WHERE owner_id=$1::uuid ORDER BY expires_at DESC, id`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StandingPolicy{}
	for rows.Next() {
		var p StandingPolicy
		if err := scanStandingPolicy(rows, &p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (d *DB) RevokeStandingPolicy(ctx context.Context, owner, id string) (bool, error) {
	tag, err := d.Pool.Exec(ctx, `
UPDATE standing_authority_policies SET revoked_at=COALESCE(revoked_at, clock_timestamp())
WHERE id=$1::uuid AND owner_id=$2::uuid`, id, owner)
	return tag.RowsAffected() == 1, err
}

type StandingCommit struct {
	GrantID, OwnerID, TermsHash, Currency string
	Categories                            []string
	AmountMinor                           int64
}

type StandingApproval struct {
	AuthorityID string    `json:"authority_id"`
	TermsHash   string    `json:"terms_hash"`
	Step        string    `json:"step"`
	Status      string    `json:"status"`
	ValidUntil  time.Time `json:"valid_until"`
}

func (d *DB) StandingApproval(ctx context.Context, dealID, hash, grantID string) (*StandingApproval, error) {
	var approval StandingApproval
	err := d.Pool.QueryRow(ctx, `
SELECT p.id::text || ':' || p.version::text, r.terms_hash, r.step, 'committed', r.valid_until
FROM standing_authority_reservations r JOIN standing_authority_policies p ON p.id=r.policy_id
WHERE r.deal_id=$1 AND r.terms_hash=$2 AND ($3='' OR p.agent_grant_id::text=$3)`,
		dealID, hash, grantID).Scan(&approval.AuthorityID, &approval.TermsHash, &approval.Step, &approval.Status, &approval.ValidUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &approval, err
}

func reserveStandingAuthority(ctx context.Context, tx pgx.Tx, dealID string, a StandingCommit) error {
	var payer, publisher string
	err := tx.QueryRow(ctx, `
SELECT acceptor_owner::text, offerer_owner::text FROM orp_deals
WHERE id=$1 AND terms_hash=$2 AND state='awaiting' AND parties IS NULL AND offer_id IS NULL
  AND waiting->>'step'='accept' AND waiting->>'party'=acceptor_party
FOR UPDATE`, dealID, a.TermsHash).Scan(&payer, &publisher)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && payer != a.OwnerID) {
		return ErrStandingApprovalRequired
	}
	if err != nil {
		return err
	}
	grantExpiry, err := lockAgentGrant(ctx, tx, a.GrantID, payer)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrStandingApprovalRequired
	}
	if err != nil {
		return err
	}
	var payout, publish string
	err = tx.QueryRow(ctx, `
SELECT COALESCE((SELECT payout FROM agent_step_modes
                 WHERE owner_id=$1::uuid AND site_id IS NULL FOR SHARE), 'ask'),
       COALESCE((SELECT placement_publish FROM agent_step_modes
                 WHERE owner_id=$2::uuid AND site_id IS NULL FOR SHARE), 'ask')`, payer, publisher).Scan(&payout, &publish)
	if err != nil {
		return err
	}
	if payout != ModeAuto || publish == ModeOff {
		return ErrStandingApprovalRequired
	}
	var id string
	err = tx.QueryRow(ctx, `
SELECT id::text FROM standing_authority_policies
WHERE agent_grant_id=$1::uuid AND owner_id=$2::uuid AND revoked_at IS NULL
  AND steps @> ARRAY['activate'] AND currency=$3 AND allowed_categories @> $4::text[]
  AND $5 BETWEEN 1 AND max_per_deal_minor
FOR UPDATE`, a.GrantID, payer, a.Currency, a.Categories, a.AmountMinor).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrStandingApprovalRequired
	}
	if err != nil {
		return err
	}
	if len(a.Categories) == 0 {
		return ErrStandingApprovalRequired
	}
	tag, err := tx.Exec(ctx, `
WITH policy AS (
    SELECT id, LEAST(expires_at, $5::timestamptz) AS valid_until, period_cap_minor,
           date_trunc(period, statement_timestamp() AT TIME ZONE 'UTC') AS period_start
    FROM standing_authority_policies WHERE id=$1::uuid
)
INSERT INTO standing_authority_reservations (deal_id, step, policy_id, terms_hash, amount_minor, period_start, valid_until)
SELECT $2, 'activate', p.id, $3, $4, p.period_start, p.valid_until FROM policy p
WHERE p.valid_until > statement_timestamp()
  AND $4::bigint + COALESCE((SELECT SUM(amount_minor) FROM standing_authority_reservations
                     WHERE policy_id=p.id AND period_start=p.period_start), 0) <= p.period_cap_minor
ON CONFLICT (deal_id, step) DO NOTHING`, id, dealID, a.TermsHash, a.AmountMinor, grantExpiry)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrStandingApprovalRequired
	}
	return err
}

func (d *DB) ActivateStandingORPDeal(ctx context.Context, commit StandingCommit, a DealActivation) error {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = reserveStandingAuthority(ctx, tx, a.ID, commit); err != nil {
		return err
	}
	changed, err := activateORPDeal(ctx, tx, a)
	if err != nil {
		return err
	}
	if !changed {
		return ErrStandingApprovalRequired
	}
	return tx.Commit(ctx)
}
