package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	StepSiteSignup       = "site_signup"
	StepOfferMatch       = "offer_match"
	StepPlacementPublish = "placement_publish"
	StepLinkChange       = "link_change"
	StepPayout           = "payout"
	StepShare            = "share"
	StepRevoke           = "revoke"
	StepList             = "list"
	StepPropose          = "propose"
	StepCounter          = "counter"
	StepAccept           = "accept"
	ModeAuto             = "auto"
	ModeAsk              = "ask"
	ModeOff              = "off"
)

// StepModes is the owner's choice for each agent step.
// An empty field on a missing row reads as ask, except propose, counter and
// revoke, which commit the owner to nothing new and read as auto. A saved
// value, including auto, is left as stored. A new site row can still store
// auto for the steps the site seed writes.
type StepModes struct {
	SiteSignup       string
	OfferMatch       string
	PlacementPublish string
	LinkChange       string
	Payout           string
	Share            string
	Revoke           string
	List             string
	Propose          string
	Counter          string
	Accept           string
}

// StepNames lists every step an owner can set, in display order.
var StepNames = []string{
	StepSiteSignup, StepOfferMatch, StepList, StepPropose, StepCounter, StepAccept,
	StepPlacementPublish, StepLinkChange, StepPayout, StepShare, StepRevoke,
}

func (m *StepModes) field(step string) *string {
	switch step {
	case StepSiteSignup:
		return &m.SiteSignup
	case StepOfferMatch:
		return &m.OfferMatch
	case StepPlacementPublish:
		return &m.PlacementPublish
	case StepLinkChange:
		return &m.LinkChange
	case StepPayout:
		return &m.Payout
	case StepShare:
		return &m.Share
	case StepRevoke:
		return &m.Revoke
	case StepList:
		return &m.List
	case StepPropose:
		return &m.Propose
	case StepCounter:
		return &m.Counter
	case StepAccept:
		return &m.Accept
	default:
		return nil
	}
}

func defaultStepMode(step string) string {
	switch step {
	case StepPropose, StepCounter, StepRevoke:
		return ModeAuto
	default:
		return ModeAsk
	}
}

func (m StepModes) Get(step string) string {
	if mode := m.field(step); mode != nil && *mode != "" {
		return *mode
	}
	return defaultStepMode(step)
}

func (m *StepModes) Set(step, mode string) bool {
	field := m.field(step)
	if field == nil {
		return false
	}
	*field = mode
	return true
}

func (m StepModes) filled() StepModes {
	for _, step := range StepNames {
		m.Set(step, m.Get(step))
	}
	return m
}

// Loosens reports whether next gives an agent more freedom than m does.
func (m StepModes) Loosens(next StepModes, steps ...string) bool {
	rank := map[string]int{ModeOff: 0, ModeAsk: 1, ModeAuto: 2}
	for _, step := range steps {
		if rank[next.Get(step)] > rank[m.Get(step)] {
			return true
		}
	}
	return false
}

func ValidStepMode(mode string) bool {
	return mode == ModeAuto || mode == ModeAsk || mode == ModeOff
}

func stepScopeKey(ownerID, siteID string) (string, bool) {
	switch {
	case ownerID != "" && siteID != "":
		return ownerID + ":" + siteID, true
	case ownerID != "":
		return "owner:" + ownerID, true
	case siteID != "":
		return "site:" + siteID, true
	default:
		return "", false
	}
}

// LoadStepModes returns the saved modes for this owner and site.
// A site row wins over an owner-wide row, except that off in either row wins.
// No row reads each step as its default. A saved auto stays auto.
func (d *DB) LoadStepModes(ctx context.Context, ownerID, siteID string) (StepModes, error) {
	return loadStepModes(ctx, d.Pool, ownerID, siteID)
}

func loadStepModes(ctx context.Context, q rowsQuerier, ownerID, siteID string) (StepModes, error) {
	if ownerID == "" && siteID == "" {
		return StepModes{}.filled(), nil
	}
	rows, err := q.Query(ctx, `
SELECT site_signup, offer_match, placement_publish, link_change, payout, share, revoke, list, propose, counter, accept
FROM agent_step_modes
WHERE (NULLIF($2,'') IS NOT NULL AND site_id = NULLIF($2,'')::uuid)
   OR (NULLIF($1,'') IS NOT NULL AND owner_id = NULLIF($1,'')::uuid AND site_id IS NULL)
ORDER BY CASE
  WHEN site_id IS NOT NULL AND owner_id IS NOT NULL THEN 0
  WHEN site_id IS NOT NULL THEN 1
  ELSE 2 END`, ownerID, siteID)
	if err != nil {
		return StepModes{}, err
	}
	saved, err := pgx.CollectRows(rows, pgx.RowToStructByPos[StepModes])
	if err != nil || len(saved) == 0 {
		return StepModes{}.filled(), err
	}
	modes := saved[0].filled()
	for _, row := range saved[1:] {
		for _, step := range StepNames {
			if row.Get(step) == ModeOff {
				modes.Set(step, ModeOff)
			}
		}
	}
	return modes, nil
}

// seedNewSitePublishAsk stores placement publish as ask for a site that was
// just created, and payout as ask so money steps wait on the owner. The
// other steps on that new site row stay auto. An existing row is left alone,
// and an owner-wide row is left alone, so a site that already chose its modes
// keeps them. A missing row reads propose, counter and revoke as auto and the rest as ask.
func seedNewSitePublishAsk(ctx context.Context, tx pgx.Tx, ownerID, siteID string) error {
	if siteID == "" {
		return errors.New("site required")
	}
	key, ok := stepScopeKey(ownerID, siteID)
	if !ok {
		return errors.New("site required")
	}
	_, err := tx.Exec(ctx, `
INSERT INTO agent_step_modes(scope_key, owner_id, site_id, site_signup, offer_match, placement_publish, link_change, payout)
SELECT $1, NULLIF($2,'')::uuid, $3::uuid, 'auto', 'auto', 'ask', 'auto', 'ask'
WHERE NOT EXISTS (
  SELECT 1 FROM agent_step_modes
  WHERE scope_key = $1
     OR (NULLIF($2,'') IS NOT NULL AND owner_id = NULLIF($2,'')::uuid AND site_id IS NULL)
)
ON CONFLICT (scope_key) DO NOTHING`, key, ownerID, siteID)
	return err
}

// SaveStepModes upserts one owner/site row. It does not rewrite other rows.
func (d *DB) SaveStepModes(ctx context.Context, ownerID, siteID string, modes StepModes) error {
	return saveStepModes(ctx, d.Pool, ownerID, siteID, modes)
}

func saveStepModes(ctx context.Context, q interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, ownerID, siteID string, modes StepModes) error {
	key, ok := stepScopeKey(ownerID, siteID)
	if !ok {
		return errors.New("owner or site required")
	}
	modes = modes.filled()
	_, err := q.Exec(ctx, `
INSERT INTO agent_step_modes(scope_key, owner_id, site_id, site_signup, offer_match, placement_publish, link_change, payout, share, revoke, list, propose, counter, accept)
VALUES($1, NULLIF($2,'')::uuid, NULLIF($3,'')::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
ON CONFLICT (scope_key) DO UPDATE SET
  site_signup = EXCLUDED.site_signup,
  offer_match = EXCLUDED.offer_match,
  placement_publish = EXCLUDED.placement_publish,
  link_change = EXCLUDED.link_change,
  payout = EXCLUDED.payout,
  share = EXCLUDED.share,
  revoke = EXCLUDED.revoke,
  list = EXCLUDED.list,
  propose = EXCLUDED.propose,
  counter = EXCLUDED.counter,
  accept = EXCLUDED.accept,
  updated_at = NOW()`, key, ownerID, siteID, modes.SiteSignup, modes.OfferMatch, modes.PlacementPublish, modes.LinkChange, modes.Payout, modes.Share, modes.Revoke, modes.List, modes.Propose, modes.Counter, modes.Accept)
	return err
}

// SiteVerified reports whether D-063b has set verified_at.
func (d *DB) SiteVerified(ctx context.Context, siteID string) (bool, error) {
	if siteID == "" {
		return false, nil
	}
	var verified bool
	err := d.Pool.QueryRow(ctx, `SELECT verified_at IS NOT NULL FROM sites WHERE id=$1`, siteID).Scan(&verified)
	return verified, err
}

// OwnerRef is an owner and the site linked on that row, if any.
type OwnerRef struct {
	ID     string
	SiteID string
}

// OwnersByEmail returns every owner who signs in with an email. Email is not
// unique.
func (d *DB) OwnersByEmail(ctx context.Context, email string) ([]OwnerRef, error) {
	rows, err := d.Pool.Query(ctx, `SELECT id::text, COALESCE(site_id::text,'') FROM owners WHERE lower(email)=lower($1) AND account_id IS NULL ORDER BY id`, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OwnerRef{}
	for rows.Next() {
		var owner OwnerRef
		if err = rows.Scan(&owner.ID, &owner.SiteID); err != nil {
			return nil, err
		}
		out = append(out, owner)
	}
	return out, rows.Err()
}

// StepApproval is one ask from outside a deal.
type StepApproval struct {
	ID      string
	Step    string
	OwnerID string
	SiteID  string
	Status  string
	Payload json.RawMessage
	Result  json.RawMessage
	Since   time.Time
}

func (d *DB) InsertStepApproval(ctx context.Context, step, ownerID, siteID string, payload []byte) (string, error) {
	if len(payload) == 0 {
		payload = []byte(`{}`)
	}
	var id string
	err := d.Pool.QueryRow(ctx, `
INSERT INTO agent_step_approvals(step, owner_id, site_id, payload)
VALUES($1, NULLIF($2,'')::uuid, NULLIF($3,'')::uuid, $4::jsonb)
RETURNING id::text`, step, ownerID, siteID, payload).Scan(&id)
	return id, err
}

// ListPendingStepApprovals lists the questions the operator answers: those
// without a person who could answer them.
func (d *DB) ListPendingStepApprovals(ctx context.Context, limit int) ([]StepApproval, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := d.Pool.Query(ctx, `
SELECT s.id::text, s.step, COALESCE(s.owner_id::text,''), COALESCE(s.site_id::text,''), s.status, s.payload, s.result, s.created_at
FROM agent_step_approvals s
WHERE s.status='pending' AND NOT EXISTS (
  SELECT 1 FROM owners o WHERE (o.id=s.owner_id OR (s.owner_id IS NULL AND o.site_id=s.site_id)) AND `+claimedOwner+`)
ORDER BY s.created_at
LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[StepApproval])
}

// OwnerStep is a question with the facts its owner needs to answer it.
type OwnerStep struct {
	StepApproval
	Product  string
	Amount   *float64
	Currency string
}

// ListOwnerStepApprovals lists the questions that wait for one owner.
func (d *DB) ListOwnerStepApprovals(ctx context.Context, ownerID string) ([]OwnerStep, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT s.id::text, s.step, COALESCE(s.owner_id::text,''), COALESCE(s.site_id::text,''), s.status, s.payload, s.result, s.created_at,
  COALESCE(p.name,''), po.amount::float8, COALESCE(po.currency,'')
FROM agent_step_approvals s
LEFT JOIN offers f ON f.id=(s.payload->>'offer_id')::uuid
LEFT JOIN products p ON p.id=f.product_id
LEFT JOIN payouts po ON po.id=(s.payload->>'payout_id')::uuid
WHERE s.status='pending' AND EXISTS (
  SELECT 1 FROM owners o WHERE o.id=$1::uuid AND (o.id=s.owner_id OR (s.owner_id IS NULL AND o.site_id=s.site_id)))
ORDER BY s.created_at DESC`, ownerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[OwnerStep])
}

// StepWaitsForOwner reports whether a person holds the account a question
// belongs to. The operator does not answer for them.
func (d *DB) StepWaitsForOwner(ctx context.Context, row StepApproval) (bool, error) {
	var waits bool
	err := d.Pool.QueryRow(ctx, `
SELECT EXISTS(SELECT 1 FROM owners o
WHERE (o.id=NULLIF($1,'')::uuid OR ($1='' AND o.site_id=NULLIF($2,'')::uuid)) AND `+claimedOwner+`)`, row.OwnerID, row.SiteID).Scan(&waits)
	return waits, err
}

func (d *DB) GetStepApproval(ctx context.Context, id string) (StepApproval, error) {
	var row StepApproval
	err := d.Pool.QueryRow(ctx, `
SELECT id::text, step, COALESCE(owner_id::text,''), COALESCE(site_id::text,''), status, payload, result, created_at
FROM agent_step_approvals WHERE id=$1`, id).Scan(&row.ID, &row.Step, &row.OwnerID, &row.SiteID, &row.Status, &row.Payload, &row.Result, &row.Since)
	return row, err
}

// PayoutMode is the payout step for a site, read on the caller's connection.
// No row means ask.
func PayoutMode(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, siteID string) (string, error) {
	var mode string
	err := q.QueryRow(ctx, `
SELECT payout FROM agent_step_modes
WHERE site_id = $1::uuid
   OR (owner_id IN (SELECT id FROM owners WHERE site_id = $1::uuid) AND site_id IS NULL)
ORDER BY CASE WHEN site_id IS NOT NULL THEN 0 ELSE 1 END
LIMIT 1`, siteID).Scan(&mode)
	if errors.Is(err, pgx.ErrNoRows) || mode == "" {
		return ModeAsk, nil
	}
	return mode, err
}

// QueuePayoutBatch records one ask for a batch payout and does not pay it.
// A pending row for the same site, payer, currency, and payment mode is left as it is.
func QueuePayoutBatch(ctx context.Context, tx pgx.Tx, siteID, currency, makerID, paymentMode string, amount float64) error {
	var exists bool
	err := tx.QueryRow(ctx, `
SELECT EXISTS(
  SELECT 1 FROM agent_step_approvals
  WHERE step='payout' AND site_id=$1 AND status='pending'
    AND payload->>'action'='batch' AND payload->>'currency'=$2 AND payload->>'payment_mode'=$3
    AND payload->>'maker_id'=$4
)`, siteID, currency, paymentMode, makerID).Scan(&exists)
	if err != nil || exists {
		return err
	}
	payload, err := json.Marshal(map[string]any{
		"action": "batch", "site_id": siteID, "currency": currency,
		"maker_id": makerID, "payment_mode": paymentMode, "amount": amount,
	})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO agent_step_approvals(step, owner_id, site_id, payload)
VALUES('payout', (SELECT id FROM owners WHERE site_id=$1 LIMIT 1), $1, $2::jsonb)`, siteID, payload)
	return err
}

// FulfillBatchPayout pays the cleared ledger for one site once an ask is approved.
// A ledger that was already stamped is left alone.
func (d *DB) FulfillBatchPayout(ctx context.Context, siteID, currency, makerID, paymentMode string) (string, bool, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = lockMoney(ctx, tx); err != nil {
		return "", false, err
	}
	var demo bool
	err = tx.QueryRow(ctx, `SELECT demo FROM sites WHERE id=$1`, siteID).Scan(&demo)
	if errors.Is(err, pgx.ErrNoRows) || demo {
		return "", false, tx.Commit(ctx)
	}
	if err != nil {
		return "", false, err
	}
	var amount float64
	err = tx.QueryRow(ctx, `
SELECT COALESCE(SUM(le.amount),0)
FROM ledger_entries le
JOIN conversions cv ON cv.id=le.conversion_id
JOIN offers o ON o.id=cv.offer_id
JOIN products p ON p.id=o.product_id
WHERE le.status='cleared' AND le.payout_id IS NULL AND le.site_id=$1
  AND le.currency=$2 AND p.maker_id=$3 AND cv.payment_mode=$4
  AND NOT EXISTS (SELECT 1 FROM clicks cl WHERE cl.id = cv.click_id AND cl.click_class = 'test')`, siteID, currency, makerID, paymentMode).Scan(&amount)
	if err != nil {
		return "", false, err
	}
	if amount <= 0 {
		return "", false, tx.Commit(ctx)
	}
	var payoutID string
	err = tx.QueryRow(ctx, `
INSERT INTO payouts (site_id, amount, currency, method, status, maker_id, payment_mode)
VALUES ($1,$2,$3,'manual','pending',$4,$5)
RETURNING id::text`, siteID, amount, currency, makerID, paymentMode).Scan(&payoutID)
	if err != nil {
		return "", false, err
	}
	tag, err := tx.Exec(ctx, `
UPDATE ledger_entries SET payout_id=$1
WHERE site_id=$2 AND currency=$3 AND status='cleared' AND payout_id IS NULL
AND conversion_id IN (
  SELECT cv.id FROM conversions cv
  JOIN offers o ON o.id=cv.offer_id
  JOIN products p ON p.id=o.product_id
  WHERE p.maker_id=$4 AND cv.payment_mode=$5
  AND NOT EXISTS (SELECT 1 FROM clicks cl WHERE cl.id = cv.click_id AND cl.click_class = 'test')
)`, payoutID, siteID, currency, makerID, paymentMode)
	if err != nil {
		return "", false, err
	}
	if tag.RowsAffected() == 0 {
		return "", false, tx.Rollback(ctx)
	}
	return payoutID, true, tx.Commit(ctx)
}

// DealApproval is who approved one step of a deal. TermsHash names the exact
// terms a person said yes to.
type DealApproval struct {
	OwnerID   string
	Party     string
	Step      string
	By        string
	TermsHash string
}

// DealOwnerApprovals reads approvals recorded for one deal.
func (d *DB) DealOwnerApprovals(ctx context.Context, dealID string) ([]DealApproval, error) {
	if d != nil && d.ApprovalsReadErr != nil {
		return nil, d.ApprovalsReadErr
	}
	rows, err := d.Pool.Query(ctx, `
SELECT payload->>'party', payload->>'step', payload->>'approved_by'
FROM agent_step_approvals
WHERE status='approved' AND payload->>'kind'='deal_approval' AND payload->>'deal_id'=$1`, dealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DealApproval
	for rows.Next() {
		var row DealApproval
		if err = rows.Scan(&row.Party, &row.Step, &row.By); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// AnswerStep records a yes or a no once. A yes is recorded before its action
// runs, so two answers cannot run it twice.
func (d *DB) AnswerStep(ctx context.Context, id string, yes bool) (bool, error) {
	tag, err := d.Pool.Exec(ctx, `
UPDATE agent_step_approvals
SET status=CASE WHEN $2 THEN 'approved' ELSE 'rejected' END, decided_at=NOW()
WHERE id=$1 AND status='pending'`, id, yes)
	return tag.RowsAffected() == 1, err
}

// FinishStep stores what the approved action returned.
func (d *DB) FinishStep(ctx context.Context, id string, result []byte) error {
	_, err := d.Pool.Exec(ctx, `UPDATE agent_step_approvals SET result=$2::jsonb WHERE id=$1 AND status='approved'`, id, result)
	return err
}

// ReopenStep puts a question back when its approved action failed.
func (d *DB) ReopenStep(ctx context.Context, id string) error {
	_, err := d.Pool.Exec(ctx, `
UPDATE agent_step_approvals SET status='pending', decided_at=NULL
WHERE id=$1 AND status='approved' AND result IS NULL`, id)
	return err
}
