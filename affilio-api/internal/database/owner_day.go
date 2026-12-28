package database

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// MonthMoney is a total in one currency.
type MonthMoney struct {
	Currency    string
	AmountMinor int64
}

const thisMonth = `>= date_trunc('month', NOW() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'`

// EarnedThisMonth is what the account confirmed that it received in this UTC
// month, for each currency.
func (d *DB) EarnedThisMonth(ctx context.Context, ownerID string) ([]MonthMoney, error) {
	return d.monthMoney(ctx, `
SELECT currency, SUM(amount_minor)::bigint FROM orp_payouts
WHERE payee_owner IN (SELECT id FROM owners WHERE `+inAccount+`) AND state='paid' AND answered_at `+thisMonth+`
GROUP BY currency ORDER BY currency`, ownerID)
}

// CommittedThisMonth is what SpentThisMonth counts for the account, for each
// currency.
func (d *DB) CommittedThisMonth(ctx context.Context, ownerID string) ([]MonthMoney, error) {
	return d.monthMoney(ctx, `
SELECT currency, SUM(amount_minor)::bigint FROM orp_deal_spend
WHERE owner_id IN (SELECT id FROM owners WHERE `+inAccount+`) AND committed_at `+thisMonth+`
GROUP BY currency ORDER BY currency`, ownerID)
}

func (d *DB) monthMoney(ctx context.Context, query, ownerID string) ([]MonthMoney, error) {
	rows, err := d.Pool.Query(ctx, query, ownerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[MonthMoney])
}

// AnsweredRequests are the requests the account has an answer to that was not
// refused or taken back.
func (d *DB) AnsweredRequests(ctx context.Context, ownerID string) (map[string]bool, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT DISTINCT request_id FROM orp_deals
WHERE request_id IS NOT NULL AND state IN ('proposed','awaiting','active','completed','disputed')
  AND offerer_owner IN (SELECT id FROM owners WHERE `+inAccount+`)`, ownerID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	answered := make(map[string]bool, len(ids))
	for _, id := range ids {
		answered[id] = true
	}
	return answered, err
}

// HiddenMatch is something the owner does not want to see again next to one of
// their requests or spaces.
type HiddenMatch struct {
	OwnerID   string
	SubjectID string
	MatchID   string
}

func (d *DB) HideMatch(ctx context.Context, m HiddenMatch) error {
	_, err := d.Pool.Exec(ctx, `
INSERT INTO hidden_matches(owner_id, subject_id, match_id) VALUES($1::uuid, $2, $3)
ON CONFLICT DO NOTHING`, m.OwnerID, m.SubjectID, m.MatchID)
	return err
}

// ShowMatches brings back everything hidden next to one request or space.
func (d *DB) ShowMatches(ctx context.Context, ownerID, subjectID string) error {
	_, err := d.Pool.Exec(ctx, `DELETE FROM hidden_matches WHERE owner_id=$1::uuid AND subject_id=$2`, ownerID, subjectID)
	return err
}

func (d *DB) HiddenMatches(ctx context.Context, ownerID string) (map[HiddenMatch]bool, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT owner_id::text, subject_id, match_id FROM hidden_matches
WHERE owner_id IN (SELECT id FROM owners WHERE `+inAccount+`)`, ownerID)
	if err != nil {
		return nil, err
	}
	matches, err := pgx.CollectRows(rows, pgx.RowToStructByPos[HiddenMatch])
	hidden := make(map[HiddenMatch]bool, len(matches))
	for _, match := range matches {
		hidden[match] = true
	}
	return hidden, err
}

func (d *DB) HasRequestOrSpace(ctx context.Context, ownerID, id string) (bool, error) {
	var has bool
	err := d.Pool.QueryRow(ctx, `
SELECT EXISTS(SELECT 1 FROM requests WHERE owner_id=$1::uuid AND id=$2)
    OR EXISTS(SELECT 1 FROM orp_spaces WHERE owner_id=$1::uuid AND id=$2)`, ownerID, id).Scan(&has)
	return has, err
}
