package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// How a dispute ended (DS07).
const (
	DisputeSettled    = "settled"
	DisputeChecked    = "checked"
	DisputeWithdrawn  = "withdrawn"
	DisputeNotSettled = "not_settled"
)

// ORPDispute is one dispute about one obligation. RepairBy is set once this
// host found the work missing and gave time to put it back. StateBefore is the
// state of the obligation when the dispute opened.
type ORPDispute struct {
	ID          string
	DealID      string
	Obligation  string
	Opener      string
	Claim       string
	StateBefore string
	Notes       []DisputeNote
	OpenedAt    time.Time
	AnswerBy    *time.Time
	AnsweredAt  *time.Time
	RemindedAt  *time.Time
	RepairBy    *time.Time
	EndsAt      time.Time
	WayOut      string
	AgreedBy    []string
	EndedAt     *time.Time
	Outcome     string
	Found       *bool
}

// DisputeNote is what one party said, with its public evidence. Suggests is a way
// out that the party's agent may not propose itself. Only that party sees it.
type DisputeNote struct {
	Party    string `json:"party"`
	At       string `json:"at"`
	Text     string `json:"text,omitempty"`
	Evidence []any  `json:"evidence,omitempty"`
	Suggests string `json:"suggests,omitempty"`
}

// CheckReview is a request to a person at Allagio to look at a check again, and
// the answer (DS12). Corrected says that the check was wrong.
type CheckReview struct {
	ID         string     `json:"id"`
	DisputeID  string     `json:"dispute"`
	DealID     string     `json:"deal"`
	AskedBy    string     `json:"asked_by"`
	Reason     string     `json:"reason"`
	Evidence   []any      `json:"evidence"`
	AskedAt    time.Time  `json:"asked_at"`
	AnswerBy   time.Time  `json:"answer_by"`
	AnsweredAt *time.Time `json:"answered_at,omitempty"`
	Corrected  *bool      `json:"corrected,omitempty"`
	Answer     string     `json:"answer,omitempty"`
}

// PayoutMove holds or cancels the unpaid money that rests on an obligation, or
// the money of a pay obligation itself. Until moves the end of a hold. Restore
// also brings back money that was cancelled.
type PayoutMove struct {
	Obligation string
	Pay        bool
	State      string
	Until      *time.Time
	Restore    bool
}

// DealChange is a new state of one deal that was read at ReadAt. Again lists
// placements of a trade that are due once more, by the time given.
type DealChange struct {
	Deal     ORPDeal
	ReadAt   time.Time
	Disputes []ORPDispute
	Payouts  []PayoutMove
	Again    map[string]time.Time
	Inbox    []ORPInboxItem
	Review   *CheckReview
}

func running(dealState string) bool { return dealState == "active" || dealState == "disputed" }

const disputeSelect = `
SELECT id, deal_id, obligation, opener, claim, state_before, notes, opened_at, answer_by, answered_at, reminded_at,
       repair_by, ends_at, way_out, agreed_by, ended_at, COALESCE(outcome,''), found
FROM orp_disputes WHERE deal_id=$1 ORDER BY opened_at, id`

func loadDisputes(ctx context.Context, q tradeQuery, dealID string) ([]ORPDispute, error) {
	rows, err := q.Query(ctx, disputeSelect, dealID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ORPDispute])
}

// ORPDisputes lists the disputes of one deal, oldest first.
func (d *DB) ORPDisputes(ctx context.Context, dealID string) ([]ORPDispute, error) {
	return loadDisputes(ctx, d.Pool, dealID)
}

// saveDisputes stores the disputes of one deal. A trade keeps since when a side
// has work missing.
func saveDisputes(ctx context.Context, tx pgx.Tx, dealID string, disputes []ORPDispute) error {
	for _, x := range disputes {
		notes, err := json.Marshal(append([]DisputeNote{}, x.Notes...))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO orp_disputes(id, deal_id, obligation, opener, claim, state_before, notes, opened_at, answer_by, answered_at,
  reminded_at, repair_by, ends_at, way_out, agreed_by, ended_at, outcome, found)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,NULLIF($17,''),$18)
ON CONFLICT (id) DO UPDATE SET notes=EXCLUDED.notes, answered_at=EXCLUDED.answered_at, reminded_at=EXCLUDED.reminded_at,
  repair_by=EXCLUDED.repair_by, ends_at=EXCLUDED.ends_at, way_out=EXCLUDED.way_out, agreed_by=EXCLUDED.agreed_by,
  ended_at=EXCLUDED.ended_at, outcome=EXCLUDED.outcome, found=EXCLUDED.found`,
			x.ID, dealID, x.Obligation, x.Opener, x.Claim, x.StateBefore, notes, x.OpenedAt, x.AnswerBy, x.AnsweredAt,
			x.RemindedAt, x.RepairBy, x.EndsAt, x.WayOut, append([]string{}, x.AgreedBy...), x.EndedAt, x.Outcome, x.Found); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `
UPDATE trades SET removed_at=(
  SELECT MIN(opened_at) FROM orp_disputes WHERE deal_id=$1 AND ended_at IS NULL AND repair_by IS NOT NULL)
WHERE deal_id=$1`, dealID)
	return err
}

func movePayouts(ctx context.Context, tx pgx.Tx, dealID string, moves []PayoutMove, now time.Time) error {
	for _, move := range moves {
		if _, err := tx.Exec(ctx, `
UPDATE orp_payouts SET state=$4,
  hold_until=CASE WHEN $4='held' THEN GREATEST(COALESCE(hold_until, $5::timestamptz), $6::timestamptz) ELSE hold_until END
WHERE deal_id=$1 AND (state IN ('held','payable') OR $7 AND state='reversed' AND NOT EXISTS (
  SELECT 1 FROM orp_deals d, jsonb_array_elements(d.obligations) o
  WHERE d.id=$1 AND (o->>'id'=orp_payouts.obligation AND o->>'state'='revoked'
    OR COALESCE(basis_obligation,'')='' AND o->>'id' NOT IN ($2, orp_payouts.obligation) AND o->>'state' IN ('failed','revoked'))))
  AND CASE WHEN $3 THEN obligation=$2 ELSE COALESCE(basis_obligation,'') IN ('',$2) END`,
			dealID, move.Obligation, move.Pay, move.State, now, move.Until, move.Restore); err != nil {
			return err
		}
	}
	return nil
}

func applyDealChange(ctx context.Context, tx pgx.Tx, change DealChange) error {
	deal := change.Deal
	tag, err := tx.Exec(ctx, `
UPDATE orp_deals SET state=$2, obligations=$3, updated_at=$4
WHERE id=$1 AND updated_at=$5`,
		deal.ID, deal.State, JSONList(deal.Obligations), deal.UpdatedAt, change.ReadAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrORPState
	}
	if err := saveDisputes(ctx, tx, deal.ID, change.Disputes); err != nil {
		return err
	}
	for obligation, due := range change.Again {
		if _, err := tx.Exec(ctx, `
UPDATE trade_placements SET due_at=$3, ends_at=NULL, seen_at=NULL WHERE deal_id=$1 AND obligation_id=$2`, deal.ID, obligation, due); err != nil {
			return err
		}
	}
	if err := answerReview(ctx, tx, change.Review); err != nil {
		return err
	}
	return movePayouts(ctx, tx, deal.ID, change.Payouts, deal.UpdatedAt)
}

func answerReview(ctx context.Context, tx pgx.Tx, review *CheckReview) error {
	if review == nil {
		return nil
	}
	tag, err := tx.Exec(ctx, `
UPDATE orp_check_reviews SET answered_at=$2, corrected=$3, answer=$4 WHERE id=$1 AND answered_at IS NULL`,
		review.ID, review.AnsweredAt, review.Corrected, review.Answer)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrORPState
	}
	return err
}

const reviewSelect = `
SELECT r.id, r.dispute_id, d.deal_id, r.asked_by, r.reason, r.evidence, r.asked_at, r.answer_by, r.answered_at, r.corrected, r.answer
FROM orp_check_reviews r JOIN orp_disputes d ON d.id=r.dispute_id `

func (d *DB) reviews(ctx context.Context, where string, args ...any) ([]CheckReview, error) {
	rows, err := d.Pool.Query(ctx, reviewSelect+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[CheckReview])
}

// DealReviews lists the reviews of one deal's checks, oldest first.
func (d *DB) DealReviews(ctx context.Context, dealID string) ([]CheckReview, error) {
	return d.reviews(ctx, `WHERE d.deal_id=$1 ORDER BY r.asked_at, r.id`, dealID)
}

// OpenReviews lists the reviews nobody answered yet, the most urgent first.
func (d *DB) OpenReviews(ctx context.Context) ([]CheckReview, error) {
	return d.reviews(ctx, `WHERE r.answered_at IS NULL ORDER BY r.answer_by, r.id`)
}

// OpenReview returns one review that still waits for its answer.
func (d *DB) OpenReview(ctx context.Context, id string) (CheckReview, bool, error) {
	list, err := d.reviews(ctx, `WHERE r.id=$1 AND r.answered_at IS NULL`, id)
	if err != nil || len(list) == 0 {
		return CheckReview{}, false, err
	}
	return list[0], true, nil
}

// AskReview stores a new review. It returns false when one is already open.
func (d *DB) AskReview(ctx context.Context, review CheckReview) (bool, error) {
	evidence, err := json.Marshal(append([]any{}, review.Evidence...))
	if err != nil {
		return false, err
	}
	tag, err := d.Pool.Exec(ctx, `
INSERT INTO orp_check_reviews(id, dispute_id, asked_by, reason, evidence, asked_at, answer_by)
VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (dispute_id) WHERE answered_at IS NULL DO NOTHING`,
		review.ID, review.DisputeID, review.AskedBy, review.Reason, evidence, review.AskedAt, review.AnswerBy)
	return tag.RowsAffected() == 1, err
}

// SaveDeal stores one change of a deal with its messages. A deal that changed
// after it was read is left as it is.
func (d *DB) SaveDeal(ctx context.Context, change DealChange) (bool, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if err := applyDealChange(ctx, tx, change); err != nil {
		if errors.Is(err, ErrORPState) {
			return false, nil
		}
		return false, err
	}
	if err := insertORPInbox(ctx, tx, change.Inbox); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// ORPObligationPaid reports whether the payee confirmed money of one pay
// obligation since then, and none of it is still open.
func (d *DB) ORPObligationPaid(ctx context.Context, dealID, obligation string, since time.Time) (bool, error) {
	var paid bool
	err := d.Pool.QueryRow(ctx, `
SELECT COALESCE(bool_and(state='paid') AND bool_or(answered_at >= $3), false)
FROM orp_payouts WHERE deal_id=$1 AND obligation=$2 AND state<>'reversed'`, dealID, obligation, since).Scan(&paid)
	return paid, err
}

// LastORPPayouts is when the newest payment of each pay obligation was created.
func (d *DB) LastORPPayouts(ctx context.Context, dealID string) (map[string]time.Time, error) {
	rows, err := d.Pool.Query(ctx, `SELECT obligation, MAX(created_at) FROM orp_payouts WHERE deal_id=$1 GROUP BY obligation`, dealID)
	if err != nil {
		return nil, err
	}
	last := map[string]time.Time{}
	var obligation string
	var at time.Time
	_, err = pgx.ForEachRow(rows, []any{&obligation, &at}, func() error {
		last[obligation] = at
		return nil
	})
	return last, err
}
