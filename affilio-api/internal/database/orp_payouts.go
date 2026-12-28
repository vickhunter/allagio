package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ORPPayout is one payout record for one pay obligation on a 0.3 deal.
type ORPPayout struct {
	ID              string
	DealID          string
	Obligation      string
	BasisObligation string
	PayerOwner      string
	PayerParty      string
	PayeeOwner      string
	PayeeParty      string
	State           string
	AmountMinor     int64
	Currency        string
	Rail            string
	Basis           string
	HoldUntil       *time.Time
	SentAt          *time.Time
	AnsweredAt      *time.Time
	Answer          string
	CreatedAt       time.Time
	// Ref is the rail's transfer reference the payer reported. ChainTx is
	// <caip2>:<hash> on a chain rail, and ChainStatus is the host's last
	// read of it (dev.allagio.settle-chain).
	Ref            string
	ChainTx        string
	ChainStatus    string
	ChainReason    string
	ChainCheckedAt *time.Time
	ChainPayTo     string
}

func scanORPPayout(row interface {
	Scan(...any) error
}) (ORPPayout, error) {
	var p ORPPayout
	var basisObligation, answer, ref, chainTx, chainStatus, chainReason, chainPayTo *string
	err := row.Scan(&p.ID, &p.DealID, &p.Obligation, &basisObligation,
		&p.PayerOwner, &p.PayerParty, &p.PayeeOwner, &p.PayeeParty,
		&p.State, &p.AmountMinor, &p.Currency, &p.Rail, &p.Basis,
		&p.HoldUntil, &p.SentAt, &p.AnsweredAt, &answer, &p.CreatedAt,
		&ref, &chainTx, &chainStatus, &chainReason, &p.ChainCheckedAt, &chainPayTo)
	for _, pair := range []struct {
		from *string
		to   *string
	}{{ref, &p.Ref}, {chainTx, &p.ChainTx}, {chainStatus, &p.ChainStatus}, {chainReason, &p.ChainReason}, {chainPayTo, &p.ChainPayTo}} {
		if pair.from != nil {
			*pair.to = *pair.from
		}
	}
	if basisObligation != nil {
		p.BasisObligation = *basisObligation
	}
	if answer != nil {
		p.Answer = *answer
	}
	return p, err
}

const orpPayoutCols = `id, deal_id, obligation, basis_obligation, payer_owner::text,
payer_party, payee_owner::text, payee_party, state, amount_minor, currency,
rail, basis, hold_until, sent_at, answered_at, answer, created_at,
ref, chain_tx, chain_status, chain_reason, chain_checked_at, chain_pay_to`

// AdvanceORPHolds moves held payouts whose hold has passed to payable and
// returns them so the caller can apply the payer's settle step and notify. A
// payout stays held while the work it rests on is not proved or is in dispute.
// When that work still waits for its last check, the payout stays held for at
// most a week more, because the page may not be readable.
func (d *DB) AdvanceORPHolds(ctx context.Context, now time.Time) ([]ORPPayout, error) {
	rows, err := d.Pool.Query(ctx, `
UPDATE orp_payouts p SET state='payable'
WHERE p.state='held' AND p.hold_until <= $1
  AND NOT EXISTS (
    SELECT 1 FROM orp_deals d, jsonb_array_elements(d.obligations) o
    WHERE d.id=p.deal_id AND COALESCE(p.basis_obligation,'') IN ('', o->>'id')
      AND NOT EXISTS (
        SELECT 1 FROM jsonb_array_elements(d.terms->'obligations') t
        WHERE t->>'id'=o->>'id' AND t->>'action'='pay')
      AND (COALESCE(o->>'state','') NOT IN ('verified','waived')
        OR (o->>'state'='verified' AND (o->>'keep_until')::timestamptz > $1)
        OR EXISTS (SELECT 1 FROM orp_disputes x WHERE x.deal_id=d.id AND x.obligation=o->>'id' AND x.ended_at IS NULL)
        OR (d.state IN ('active','disputed') AND o->>'state'='verified' AND o->>'next_check' IS NOT NULL
          AND p.hold_until > $1 - INTERVAL '7 days')))
RETURNING `+orpPayoutCols, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ORPPayout
	for rows.Next() {
		p, err := scanORPPayout(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ORPPayoutDeal is the payout planner's read of a two-party deal.
type ORPPayoutDeal struct {
	ID            string
	OffererOwner  string
	AcceptorOwner string
	OffererParty  string
	AcceptorParty string
	Obligations   []map[string]any
	States        []map[string]any
}

// ListORPPayoutDeals selects missing payout keys. Without an explicit after,
// a placement earns its own record and a whole deal shares one empty key.
func (d *DB) ListORPPayoutDeals(ctx context.Context, dealID string) ([]ORPPayoutDeal, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT id, COALESCE(offerer_owner::text,''), COALESCE(acceptor_owner::text,''),
       offerer_party, acceptor_party, terms, obligations
FROM orp_deals d
WHERE state IN ('active','revoked') AND parties IS NULL AND ($1 = '' OR id=$1)
  AND EXISTS (
    SELECT 1 FROM jsonb_array_elements(d.terms->'obligations') pay,
                  jsonb_array_elements(d.obligations) work
    WHERE pay->>'action'='pay' AND pay->'amount' ? 'amount_minor'
      AND work->>'state' IN ('verified','waived')
      AND (pay->>'after'=work->>'id' OR (pay->>'after' IS NULL AND pay->>'per' IN ('deal','placement')))
      AND NOT EXISTS (
        SELECT 1 FROM jsonb_array_elements(d.obligations) o
        WHERE o->>'id'=pay->>'id' AND o->>'state'='revoked')
      AND NOT EXISTS (
        SELECT 1 FROM orp_payouts p
        WHERE p.deal_id=d.id AND p.obligation=pay->>'id'
          AND COALESCE(p.basis_obligation,'')=CASE
            WHEN pay->>'after' IS NULL AND pay->>'per'='deal' THEN ''
            ELSE work->>'id' END))
ORDER BY created_at`, dealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ORPPayoutDeal
	for rows.Next() {
		var deal ORPPayoutDeal
		var termsRaw, statesRaw []byte
		var offererOwner, acceptorOwner *string
		if err = rows.Scan(&deal.ID, &offererOwner, &acceptorOwner,
			&deal.OffererParty, &deal.AcceptorParty, &termsRaw, &statesRaw); err != nil {
			return nil, err
		}
		if offererOwner != nil {
			deal.OffererOwner = *offererOwner
		}
		if acceptorOwner != nil {
			deal.AcceptorOwner = *acceptorOwner
		}
		var terms struct {
			Obligations []map[string]any `json:"obligations"`
		}
		if err = json.Unmarshal(termsRaw, &terms); err != nil {
			return nil, err
		}
		deal.Obligations = terms.Obligations
		if err = json.Unmarshal(statesRaw, &deal.States); err != nil {
			deal.States = nil
		}
		out = append(out, deal)
	}
	return out, rows.Err()
}

// MintORPPayout stores one planned payout. The dedup index makes a repeat
// plan a no-op, so created is false on replays.
func (d *DB) MintORPPayout(ctx context.Context, p ORPPayout) (created bool, err error) {
	var basisObligation *string
	if p.BasisObligation != "" {
		basisObligation = &p.BasisObligation
	}
	tag, err := d.Pool.Exec(ctx, `
INSERT INTO orp_payouts(id, deal_id, obligation, basis_obligation, payer_owner,
  payer_party, payee_owner, payee_party, state, amount_minor, currency, rail,
  basis, hold_until)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
ON CONFLICT DO NOTHING`, p.ID, p.DealID, p.Obligation, basisObligation,
		p.PayerOwner, p.PayerParty, p.PayeeOwner, p.PayeeParty, p.State,
		p.AmountMinor, p.Currency, p.Rail, p.Basis, p.HoldUntil)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (d *DB) GetORPPayout(ctx context.Context, id string) (ORPPayout, bool, error) {
	p, err := scanORPPayout(d.Pool.QueryRow(ctx, `SELECT `+orpPayoutCols+` FROM orp_payouts WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return ORPPayout{}, false, nil
	}
	return p, err == nil, err
}

// SettleORPPayout moves a payable payout to sent: the payer reported it, which
// does not mean the money arrived.
func (d *DB) SettleORPPayout(ctx context.Context, id string, now time.Time) (ORPPayout, bool, error) {
	p, err := scanORPPayout(d.Pool.QueryRow(ctx, `
UPDATE orp_payouts SET state='sent', sent_at=$2
WHERE id=$1 AND state='payable'
RETURNING `+orpPayoutCols, id, now))
	if errors.Is(err, pgx.ErrNoRows) {
		return ORPPayout{}, false, nil
	}
	return p, err == nil, err
}

// AnswerORPPayout records the payee's answer to a sent payout whose ref is the
// one the payee saw. confirm moves it to paid and reserves its transaction:
// other payouts to this payee that named it become a mismatch with reason
// tx_used.
// not_received keeps it sent, so the payee can still dispute by due and the
// payer can send another ref. It returns the answered payout, then the ones
// that lost the transaction, and nothing when the payout is not waiting for
// this answer.
func (d *DB) AnswerORPPayout(ctx context.Context, id, ref, answer string, now time.Time) ([]ORPPayout, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var chainTx string
	err = tx.QueryRow(ctx, `SELECT COALESCE(chain_tx,'') FROM orp_payouts
WHERE id=$1 AND state='sent' AND COALESCE(ref,'')=$2`, id, ref).Scan(&chainTx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if chainTx != "" {
		if err := lockORPChainTx(ctx, tx, chainTx); err != nil {
			return nil, err
		}
		if answer == "confirm" {
			used, err := orpChainTxUsed(ctx, tx, chainTx, id)
			if err != nil {
				return nil, err
			}
			if used {
				return nil, ErrORPRefUsed
			}
		}
	}
	answered, err := scanORPPayout(tx.QueryRow(ctx, `
UPDATE orp_payouts SET answered_at=$3, answer=$4,
  state=CASE WHEN $4='confirm' THEN 'paid' ELSE state END
WHERE id=$1 AND state='sent' AND COALESCE(ref,'')=$2
RETURNING `+orpPayoutCols, id, ref, now, answer))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := []ORPPayout{answered}
	if chainTx != "" && answer == "confirm" {
		rows, err := tx.Query(ctx, `
UPDATE orp_payouts SET chain_status='mismatch', chain_reason='tx_used'
WHERE chain_tx=$1 AND id<>$2 AND state='sent' AND payee_owner=$3::uuid
RETURNING `+orpPayoutCols, chainTx, id, answered.PayeeOwner)
		if err != nil {
			return nil, err
		}
		lost, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ORPPayout, error) { return scanORPPayout(row) })
		if err != nil {
			return nil, err
		}
		out = append(out, lost...)
	}
	return out, tx.Commit(ctx)
}

// ORPPayoutsForOwner lists payouts where the owner pays or receives.
func (d *DB) ORPPayoutsForOwner(ctx context.Context, ownerID string) ([]ORPPayout, error) {
	return d.listORPPayouts(ctx, `payer_owner=$1::uuid OR payee_owner=$1::uuid ORDER BY created_at DESC LIMIT 100`, ownerID)
}

// ListORPDealPayouts lists the payouts of one deal, oldest first.
func (d *DB) ListORPDealPayouts(ctx context.Context, dealID string) ([]ORPPayout, error) {
	return d.listORPPayouts(ctx, `deal_id=$1 ORDER BY created_at, id`, dealID)
}

func (d *DB) listORPPayouts(ctx context.Context, where, arg string) ([]ORPPayout, error) {
	rows, err := d.Pool.Query(ctx, `SELECT `+orpPayoutCols+` FROM orp_payouts WHERE `+where, arg)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ORPPayout, error) { return scanORPPayout(row) })
}

// InsertORPInbox writes one host message into a party's inbox outside a
// message transaction: payout records mint by the sweep, not by a reply.
func (d *DB) InsertORPInbox(ctx context.Context, ownerID string, message []byte) error {
	_, err := d.Pool.Exec(ctx, `INSERT INTO orp_inbox(owner_id, message) VALUES($1::uuid,$2)`, ownerID, message)
	return err
}

// AwaitsPayer reports whether the payer still has to send the transfer or name
// a better one.
func (p ORPPayout) AwaitsPayer() bool {
	if p.State == "payable" {
		return true
	}
	return p.State == "sent" && p.ChainTx != "" && (p.ChainStatus != "verified" || p.Answer == "not_received")
}
