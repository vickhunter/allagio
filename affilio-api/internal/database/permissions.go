package database

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// PermissionLimits are the amounts an agent may commit without asking. A nil
// field is a limit the owner did not set.
type PermissionLimits struct {
	Currency         string
	MaxPerDealMinor  *int64
	MaxPerMonthMinor *int64
	AskAboveMinor    *int64
	MinPriceMinor    *int64
}

func (l PermissionLimits) Set() bool {
	return l.MaxPerDealMinor != nil || l.MaxPerMonthMinor != nil || l.AskAboveMinor != nil || l.MinPriceMinor != nil
}

// over returns l with the amounts it does not set taken from general.
func (l PermissionLimits) over(general PermissionLimits) (merged PermissionLimits, mixed bool) {
	if !l.Set() {
		return general, false
	}
	if general.Set() && general.Currency != l.Currency {
		return l, true
	}
	l.MaxPerDealMinor = cmp.Or(l.MaxPerDealMinor, general.MaxPerDealMinor)
	l.MaxPerMonthMinor = cmp.Or(l.MaxPerMonthMinor, general.MaxPerMonthMinor)
	l.AskAboveMinor = cmp.Or(l.AskAboveMinor, general.AskAboveMinor)
	l.MinPriceMinor = cmp.Or(l.MinPriceMinor, general.MinPriceMinor)
	return l, false
}

// AgentPermissions is what one owner stored for one agent. An empty step uses
// the owner's general choice.
type AgentPermissions struct {
	Steps  map[string]string
	Limits PermissionLimits
}

// Permissions are the choices in force for one agent of one owner.
type Permissions struct {
	Modes  StepModes
	Limits PermissionLimits
	// MonthAgentID is set when the monthly limit is the agent's own, so the
	// total counts only that agent's deals.
	MonthAgentID string
	// MixedCurrency is true when the agent's own amounts and the general ones
	// use different currencies, so they cannot be compared.
	MixedCurrency bool
	// AcceptAsk is true when the owner told this agent to ask before accepting.
	AcceptAsk bool
	Paused    bool
	// Claimed is false until a person has taken over the account.
	Claimed bool
	// Foreign is true for a party whose owner decides on another host.
	Foreign bool
}

type OwnerAgent struct {
	ID        string
	OwnerID   string
	Name      string
	Kind      string
	ExpiresAt time.Time
}

type ORPDealAgent struct {
	OwnerID string
	AgentID string
}

// DealSpend is money one owner commits when a deal becomes active. MonthCap is
// nil when a person said yes to the deal.
type DealSpend struct {
	OwnerID     string
	AgentID     string
	Currency    string
	AmountMinor int64
	MonthCap    *int64
	CapAgentID  string
}

type rowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

const permissionCols = `COALESCE(currency,''), max_per_deal_minor, max_per_month_minor, ask_above_minor, min_price_minor`

func (l *PermissionLimits) dest() []any {
	return []any{&l.Currency, &l.MaxPerDealMinor, &l.MaxPerMonthMinor, &l.AskAboveMinor, &l.MinPriceMinor}
}

// GeneralPermissions returns the owner's general limits and whether every
// agent is stopped.
func (d *DB) GeneralPermissions(ctx context.Context, ownerID string) (PermissionLimits, bool, error) {
	return generalPermissions(ctx, d.Pool, ownerID)
}

func generalPermissions(ctx context.Context, q rowQuerier, ownerID string) (PermissionLimits, bool, error) {
	var limits PermissionLimits
	var paused bool
	err := q.QueryRow(ctx, `SELECT paused, `+permissionCols+`
FROM agent_permissions WHERE scope_key='owner:' || $1::text`, ownerID).Scan(append([]any{&paused}, limits.dest()...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return PermissionLimits{}, false, nil
	}
	return limits, paused, err
}

func (d *DB) AgentPermissions(ctx context.Context, ownerID, agentID string) (AgentPermissions, error) {
	own := AgentPermissions{Steps: map[string]string{}}
	if agentID == "" {
		return own, nil
	}
	var steps []byte
	err := d.Pool.QueryRow(ctx, `SELECT steps, `+permissionCols+`
FROM agent_permissions WHERE owner_id=$1::uuid AND agent_id=$2::uuid`, ownerID, agentID).Scan(append([]any{&steps}, own.Limits.dest()...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return own, nil
	}
	if err != nil {
		return own, err
	}
	return own, json.Unmarshal(steps, &own.Steps)
}

// claimedOwner is true for an owner o that a person signs in to.
const claimedOwner = `(NOT COALESCE(o.agent_only,false) OR COALESCE(o.human_login,false))`

// LoadPermissions resolves the choices for one agent. A choice for the agent
// beats the site's, which beats the general one, and off at any level wins.
func (d *DB) LoadPermissions(ctx context.Context, ownerID, agentID string) (Permissions, error) {
	var p Permissions
	var siteID string
	err := d.Pool.QueryRow(ctx, `
SELECT COALESCE(o.site_id::text,''), `+claimedOwner+`, o.issuer='orp-federated'
FROM owners o WHERE o.id=$1::uuid`, ownerID).Scan(&siteID, &p.Claimed, &p.Foreign)
	if err != nil {
		return p, err
	}
	if p.Modes, err = d.LoadStepModes(ctx, ownerID, siteID); err != nil {
		return p, err
	}
	if p.Limits, p.Paused, err = d.GeneralPermissions(ctx, ownerID); err != nil {
		return p, err
	}
	own, err := d.AgentPermissions(ctx, ownerID, agentID)
	if err != nil {
		return p, err
	}
	p.Modes = p.Modes.inForce(own.Steps, p.Paused)
	p.AcceptAsk = own.Steps[StepAccept] == ModeAsk
	p.Limits, p.MixedCurrency = own.Limits.over(p.Limits)
	if own.Limits.MaxPerMonthMinor != nil {
		p.MonthAgentID = agentID
	}
	return p, nil
}

func (m StepModes) inForce(own map[string]string, paused bool) StepModes {
	for step, mode := range own {
		if m.Get(step) != ModeOff {
			m.Set(step, mode)
		}
	}
	if paused {
		for _, step := range StepNames {
			if step != StepRevoke {
				m.Set(step, ModeOff)
			}
		}
	}
	return m
}

// AgentStepModes are the modes that bind an agent right now: the saved ones,
// this agent's own choices, and the pause.
func (d *DB) AgentStepModes(ctx context.Context, ownerID, siteID, agentID string) (StepModes, error) {
	modes, err := d.LoadStepModes(ctx, ownerID, siteID)
	if err != nil || ownerID == "" {
		return modes, err
	}
	_, paused, err := d.GeneralPermissions(ctx, ownerID)
	if err != nil {
		return modes, err
	}
	own, err := d.AgentPermissions(ctx, ownerID, agentID)
	return modes.inForce(own.Steps, paused), err
}

var ErrLooserStepMode = errors.New("only the owner can loosen a step")

// TightenAgentStepModes compares and saves only the steps this agent named.
func (d *DB) TightenAgentStepModes(ctx context.Context, ownerID, siteID, agentID string, patch map[string]string) error {
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if err := lockAccount(ctx, tx, ownerID); err != nil {
			return err
		}
		// Lock the agent's choices even on its first change.
		var steps map[string]string
		err := tx.QueryRow(ctx, `
INSERT INTO agent_permissions(scope_key, owner_id, agent_id)
VALUES('agent:' || $2::text, $1::uuid, $2::uuid)
ON CONFLICT (scope_key) DO UPDATE SET updated_at=NOW()
WHERE agent_permissions.owner_id=EXCLUDED.owner_id
RETURNING steps`, ownerID, agentID).Scan(&steps)
		if err != nil {
			return err
		}
		modes, err := loadStepModes(ctx, tx, ownerID, siteID)
		if err != nil {
			return err
		}
		_, paused, err := generalPermissions(ctx, tx, ownerID)
		if err != nil {
			return err
		}
		before := modes.inForce(steps, paused)
		next := before
		stricter := map[string]string{}
		for step, mode := range patch {
			next.Set(step, mode)
			// A stored auto would outlast a stricter general choice the owner
			// makes later.
			if mode != ModeAuto {
				stricter[step] = mode
			}
		}
		if before.Loosens(next, StepNames...) {
			return ErrLooserStepMode
		}
		_, err = tx.Exec(ctx, `
UPDATE agent_permissions SET steps=COALESCE(NULLIF(steps, 'null'::jsonb), '{}'::jsonb) || $3::jsonb
WHERE owner_id=$1::uuid AND agent_id=$2::uuid`, ownerID, agentID, stricter)
		return err
	})
}

// SaveGeneralPermissions stores the general steps and limits together, for
// every owner row of the account.
func (d *DB) SaveGeneralPermissions(ctx context.Context, ownerID string, modes StepModes, limits PermissionLimits) error {
	return d.eachAccountOwner(ctx, ownerID, func(tx pgx.Tx, o Owner) error {
		if err := saveOwnerStepModes(ctx, tx, o.ID, o.SiteID, modes); err != nil {
			return err
		}
		return saveGeneralLimits(ctx, tx, o.ID, limits)
	})
}

func saveGeneralLimits(ctx context.Context, tx pgx.Tx, ownerID string, limits PermissionLimits) error {
	_, err := tx.Exec(ctx, `
INSERT INTO agent_permissions(scope_key, owner_id, currency, max_per_deal_minor, max_per_month_minor, ask_above_minor, min_price_minor)
VALUES('owner:' || $1::text, $1::uuid, NULLIF($2,''), $3, $4, $5, $6)
ON CONFLICT (scope_key) DO UPDATE SET currency=EXCLUDED.currency, max_per_deal_minor=EXCLUDED.max_per_deal_minor,
  max_per_month_minor=EXCLUDED.max_per_month_minor, ask_above_minor=EXCLUDED.ask_above_minor,
  min_price_minor=EXCLUDED.min_price_minor, updated_at=NOW()`,
		ownerID, limits.Currency, limits.MaxPerDealMinor, limits.MaxPerMonthMinor, limits.AskAboveMinor, limits.MinPriceMinor)
	return err
}

// SaveOwnerStepModes stores the owner's steps for the account and its sites, so
// that an older row cannot keep a step off.
func (d *DB) SaveOwnerStepModes(ctx context.Context, ownerID string, modes StepModes) error {
	return d.eachAccountOwner(ctx, ownerID, func(tx pgx.Tx, o Owner) error {
		return saveOwnerStepModes(ctx, tx, o.ID, o.SiteID, modes)
	})
}

func saveOwnerStepModes(ctx context.Context, tx pgx.Tx, ownerID, siteID string, modes StepModes) error {
	if err := saveStepModes(ctx, tx, ownerID, "", modes); err != nil || siteID == "" {
		return err
	}
	return saveStepModes(ctx, tx, ownerID, siteID, modes)
}

func (d *DB) SaveAgentPermissions(ctx context.Context, ownerID, agentID string, own AgentPermissions) error {
	steps, err := json.Marshal(own.Steps)
	if err != nil {
		return err
	}
	l := own.Limits
	_, err = d.Pool.Exec(ctx, `
INSERT INTO agent_permissions(scope_key, owner_id, agent_id, steps, currency, max_per_deal_minor, max_per_month_minor, ask_above_minor, min_price_minor)
VALUES('agent:' || $2::text, $1::uuid, $2::uuid, $3, NULLIF($4,''), $5, $6, $7, $8)
ON CONFLICT (scope_key) DO UPDATE SET steps=EXCLUDED.steps, currency=EXCLUDED.currency,
  max_per_deal_minor=EXCLUDED.max_per_deal_minor, max_per_month_minor=EXCLUDED.max_per_month_minor,
  ask_above_minor=EXCLUDED.ask_above_minor, min_price_minor=EXCLUDED.min_price_minor, updated_at=NOW()
WHERE agent_permissions.owner_id=EXCLUDED.owner_id`,
		ownerID, agentID, steps, l.Currency, l.MaxPerDealMinor, l.MaxPerMonthMinor, l.AskAboveMinor, l.MinPriceMinor)
	return err
}

func (d *DB) SetAgentsPaused(ctx context.Context, ownerID string, paused bool) error {
	return d.eachAccountOwner(ctx, ownerID, func(tx pgx.Tx, o Owner) error {
		return saveAgentsPaused(ctx, tx, o.ID, paused)
	})
}

func saveAgentsPaused(ctx context.Context, tx pgx.Tx, ownerID string, paused bool) error {
	_, err := tx.Exec(ctx, `
INSERT INTO agent_permissions(scope_key, owner_id, paused) VALUES('owner:' || $1::text, $1::uuid, $2)
ON CONFLICT (scope_key) DO UPDATE SET paused=EXCLUDED.paused, updated_at=NOW()`, ownerID, paused)
	return err
}

// OwnerAgents lists the agents of an owner's account: connected apps, and
// joined agents also after their access ran out. The ids are the ones
// permissions are stored for.
func (d *DB) OwnerAgents(ctx context.Context, ownerID string) ([]OwnerAgent, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT g.id::text, g.owner_id::text, c.name, 'connected', g.expires_at
FROM oauth_grants g JOIN oauth_clients c ON c.id=g.client_id
WHERE g.owner_id IN (SELECT id FROM owners WHERE `+inAccount+`) AND g.revoked_at IS NULL AND g.expires_at>NOW()
UNION ALL
SELECT id::text, owner_id::text, 'Agent ' || token_prefix, 'joined', expires_at
FROM agent_join_tokens
WHERE owner_id IN (SELECT id FROM owners WHERE `+inAccount+`) AND revoked_at IS NULL
ORDER BY 5 DESC, 1
LIMIT 50`, ownerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[OwnerAgent])
}

// SpentThisMonth is what deals already committed in this UTC month. A deal
// that was stopped still counts. An empty agentID counts every agent of the
// account.
func (d *DB) SpentThisMonth(ctx context.Context, ownerID, agentID, currency string) (int64, error) {
	return spentThisMonth(ctx, d.Pool, ownerID, agentID, currency)
}

func spentThisMonth(ctx context.Context, q rowQuerier, ownerID, agentID, currency string) (int64, error) {
	var total int64
	err := q.QueryRow(ctx, `
SELECT COALESCE(SUM(amount_minor),0)::bigint FROM orp_deal_spend
WHERE owner_id IN (SELECT id FROM owners WHERE `+inAccount+`) AND currency=$2 AND ($3='' OR agent_id::text=$3)
  AND committed_at `+thisMonth, ownerID, currency, agentID).Scan(&total)
	return total, err
}

func recordDealSpend(ctx context.Context, tx pgx.Tx, dealID string, s DealSpend) error {
	if s.MonthCap != nil {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('deal-spend:' || COALESCE(account_id,id)::text)) FROM owners WHERE id=$1::uuid`, s.OwnerID); err != nil {
			return err
		}
		spent, err := spentThisMonth(ctx, tx, s.OwnerID, s.CapAgentID, s.Currency)
		if err != nil {
			return err
		}
		if spent+s.AmountMinor > *s.MonthCap {
			return fmt.Errorf("%w: the monthly limit is used up", ErrORPState)
		}
	}
	_, err := tx.Exec(ctx, `
INSERT INTO orp_deal_spend(deal_id, owner_id, agent_id, currency, amount_minor)
VALUES($1, $2::uuid, NULLIF($3,'')::uuid, $4, $5)
ON CONFLICT (deal_id, owner_id, currency) DO NOTHING`, dealID, s.OwnerID, s.AgentID, s.Currency, s.AmountMinor)
	return err
}

func applyDealAuthority(ctx context.Context, tx pgx.Tx, effect ORPEffect) error {
	for _, agent := range effect.Agents {
		if agent.OwnerID == "" || agent.AgentID == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO orp_deal_agents(deal_id, owner_id, agent_id) VALUES($1, $2::uuid, $3::uuid)
ON CONFLICT (deal_id, owner_id) DO UPDATE SET agent_id=EXCLUDED.agent_id`, effect.DealID, agent.OwnerID, agent.AgentID); err != nil {
			return err
		}
	}
	for i := range effect.Approvals {
		if err := insertDealApproval(ctx, tx, effect.DealID, &effect.Approvals[i]); err != nil {
			return err
		}
	}
	for _, spend := range effect.Spend {
		if err := recordDealSpend(ctx, tx, effect.DealID, spend); err != nil {
			return err
		}
	}
	return nil
}

// DealAgents maps each owner on a deal to the agent that last spoke for them.
func (d *DB) DealAgents(ctx context.Context, dealID string) (map[string]string, error) {
	rows, err := d.Pool.Query(ctx, `SELECT owner_id::text, agent_id::text FROM orp_deal_agents WHERE deal_id=$1`, dealID)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var owner, agent string
	_, err = pgx.ForEachRow(rows, []any{&owner, &agent}, func() error {
		out[owner] = agent
		return nil
	})
	return out, err
}

// OwnersWhoApproved returns the owners who said yes in person to these exact
// terms, with the step they answered. A yes to a standing offer is "list", and
// a yes to this deal counts before it.
func (d *DB) OwnersWhoApproved(ctx context.Context, dealID, termsHash string) (map[string]string, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT owner_id::text, payload->>'step' FROM agent_step_approvals
WHERE status='approved' AND payload->>'kind'='deal_approval' AND payload->>'deal_id'=$1
  AND payload->>'terms_hash'=$2 AND payload->>'approved_by'='owner'
  AND payload->>'step' IN ('accept','negotiate','list')
ORDER BY payload->>'step'='list' DESC`, dealID, termsHash)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var owner, step string
	_, err = pgx.ForEachRow(rows, []any{&owner, &step}, func() error {
		out[owner] = step
		return nil
	})
	return out, err
}

// PassORPDeal moves an awaiting deal's question on without activating it: to
// the other owner after one said yes, or back to proposed when the owner wants
// different terms.
func (d *DB) PassORPDeal(ctx context.Context, deal ORPDeal, expectWaiting json.RawMessage, approval *DealApproval, inbox []ORPInboxItem) (bool, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
UPDATE orp_deals SET state=$2, waiting=$3, updated_at=$4
WHERE id=$1 AND state IN ('awaiting','pending') AND terms_hash=$5 AND waiting IS NOT DISTINCT FROM $6::jsonb`,
		deal.ID, deal.State, nullJSON(deal.Waiting), deal.UpdatedAt, deal.TermsHash, nullJSON(expectWaiting))
	if err != nil || tag.RowsAffected() != 1 {
		return false, err
	}
	if err = insertDealApproval(ctx, tx, deal.ID, approval); err != nil {
		return false, err
	}
	if err = insertORPInbox(ctx, tx, inbox); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
