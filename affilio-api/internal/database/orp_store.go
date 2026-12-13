package database

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"affilio-api/internal/orp"

	"github.com/jackc/pgx/v5"
)

// ErrORPReplay is a stored message id reused with different content.
var ErrORPReplay = errors.New("orp replay")

// ErrORPState is a conditional deal update that matched no row.
// The message transaction rolls back, so the accept is not stored.
var ErrORPState = errors.New("orp state")

// ErrORPNotOpener is a dispute withdraw whose sender is not the known opener.
var ErrORPNotOpener = errors.New("orp opener")

// ErrORPOpenerUnknown means stored dispute history does not name one opener.
// The caller is not told they are the wrong party.
var ErrORPOpenerUnknown = errors.New("orp opener unknown")

// ErrORPNotObligor is an obligation revoke whose sender is not the obligor.
var ErrORPNotObligor = errors.New("orp obligor")

// ErrORPMsgChain is an E8 violation: prev does not name the sender's previous
// message in the deal, or prev is missing after the sender started chaining.
var ErrORPMsgChain = errors.New("orp message chain")

// ORPRepeatWindow is how soon a later human click follows the previous
// counted click on the same tracking entry before it is stored as repeat.
// A click at exactly this gap still counts. The click instant is stored in
// the parties JSON with sub-second precision, so the gap is exactly this
// long. The comparison uses that stored timestamp only. No user agent,
// address, or client identifier is stored.
const ORPRepeatWindow = 5 * time.Second

// ORPRecord is the idempotency row for one party message.
type ORPRecord struct {
	Party  string
	ID     string
	Hash   string
	Status int
	Reply  []byte
}

// ORPOffer is a standing test offer. Terms are the public offer text.
// Listed is false while the offerer's list step is ask. Discover skips it.
type ORPOffer struct {
	ID        string
	OwnerID   string
	Party     string
	Terms     json.RawMessage
	TermsHash string
	Limit     int
	CreatedAt time.Time
	Listed    bool
	Waiting   json.RawMessage
}

// ORPDeal is a test-pool deal. It is not a placement and it is not a payout.
type ORPDeal struct {
	ID            string
	OfferID       string
	OffererOwner  string
	AcceptorOwner string
	OffererParty  string
	AcceptorParty string
	Terms         json.RawMessage
	TermsHash     string
	State         string
	Waiting       json.RawMessage
	Obligations   json.RawMessage
	Bound         json.RawMessage
	// Parties is the 0.4 many-party document. Nil on an ORP 0.3 row.
	Parties json.RawMessage
	// Tracking is the 0.3 tracked-link document ({tracking, clicks,
	// link_receipts}) minted on first activate. Nil until then; a 0.4 row
	// keeps the same data inside Parties instead.
	Tracking  json.RawMessage
	UpdatedAt time.Time
	CreatedAt time.Time
	// WireApprovals is who approved each ask step for this 0.4 response.
	// It is not a column. The rows already live in agent_step_approvals
	// or in the parties document.
	WireApprovals []DealApproval
	// ApprovalsUnavailable is set on an ORP 0.4 read when the approval
	// query fails. The response stays HTTP 200 and names that failure.
	// A 0.3 body never copies this flag.
	ApprovalsUnavailable bool
}

// ORPInboxItem is one stored host message for a party.
type ORPInboxItem struct {
	OwnerID string
	Message json.RawMessage
}

// ORPSpace is one registered space a party offers for deal work.
// Space holds the full object including locator; hosts strip locator
// before showing the space to another party.
type ORPSpace struct {
	ID      string
	OwnerID string
	Party   string
	Space   json.RawMessage
	Listed  bool
	Waiting json.RawMessage
}

// ORPSpaceRef names one space for a withdraw effect.
type ORPSpaceRef struct {
	OwnerID string
	ID      string
}

// ORPEffect is the state written with one message. Empty fields write nothing.
type ORPEffect struct {
	Offer             *ORPOffer
	Deal              *ORPDeal
	UpdateObligations json.RawMessage
	UpdateDealID      string
	// UpdateState moves that deal to a new state when its current state is
	// one of UpdateFrom. An empty UpdateFrom, or a row in another state,
	// is an error.
	UpdateState string
	UpdateFrom  []string
	// UpdateWaiting replaces the deal's waiting marker in the same update;
	// ClearWaiting removes it. Neither set leaves the marker as stored.
	UpdateWaiting json.RawMessage
	ClearWaiting  bool
	// UpdateTerms/UpdateTermsHash replace the deal's terms in the same update;
	// a counter uses them so a stale accept fails terms_mismatch.
	UpdateTerms     json.RawMessage
	UpdateTermsHash string
	UpdatedAt       time.Time
	Inbox           []ORPInboxItem
	// Space upserts one space; SpaceWithdraw marks one withdrawn.
	Space         *ORPSpace
	SpaceWithdraw *ORPSpaceRef
	// ManyUpdate rewrites one 0.4 deal. ManyExpectHash and ManyExpectAt must
	// still match, or the transaction rolls back.
	ManyUpdate     *ORPDeal
	ManyExpectHash string
	ManyExpectAt   time.Time
	// OfferUpdate refreshes a standing offer's terms and window.
	OfferUpdate      *ORPOffer
	ListingDecision  *ORPListingDecision
	ExpectEscalation string
	DisputeCutoff    time.Time
	// RevokeObligationID revokes one obligation on UpdateDealID.
	// The locked row must still be active, ExpectUpdatedAt must still match,
	// the obligation must still be pending or claimed, and Sender must be
	// that obligation's obligor. A stale row returns ErrORPState.
	// A sender who is not the obligor returns ErrORPNotObligor.
	RevokeObligationID string
	ExpectUpdatedAt    time.Time
	Sender             string
	// DisputeWithdrawFrom is the party attempting to withdraw the open dispute.
	// Stored dispute messages must name that party as the single opener.
	DisputeWithdrawFrom string
	// Chain carries the E8 envelope for one party message that names a deal.
	// Set on every stored party message with a deal field.
	MsgChain *ORPMsgChain
}

// ORPMsgChain is one link in a sender's per-deal hash chain.
type ORPMsgChain struct {
	Deal  string
	Party string
	Prev  string
	Hash  string
}

// applyORPMsgChain is E8: the locked row is the sender's previous message hash in
// this deal. A missing row means the sender has sent nothing in this deal, so a
// prev has no message to point at. Once used_prev latches, every later message
// must carry the matching prev.
func applyORPMsgChain(ctx context.Context, tx pgx.Tx, chain *ORPMsgChain) error {
	// Claim the row first: a bare SELECT FOR UPDATE locks nothing when the
	// sender has no row yet, so two concurrent first messages could both
	// pass. ON CONFLICT DO NOTHING makes the row exist for exactly one
	// winner; the loser then sees the winner's hash below and is evaluated
	// against it rather than erroring on the unique key.
	_, err := tx.Exec(ctx, `
INSERT INTO orp_msg_chain(deal_id, party, last_hash, used_prev)
VALUES($1,$2,'',false)
ON CONFLICT (deal_id, party) DO NOTHING`, chain.Deal, chain.Party)
	if err != nil {
		return err
	}
	var lastHash string
	var usedPrev bool
	err = tx.QueryRow(ctx, `
SELECT last_hash, used_prev FROM orp_msg_chain
WHERE deal_id=$1 AND party=$2 FOR UPDATE`, chain.Deal, chain.Party).Scan(&lastHash, &usedPrev)
	if err != nil {
		return err
	}
	if chain.Prev == "" {
		if usedPrev {
			return ErrORPMsgChain
		}
	} else if chain.Prev != lastHash {
		return ErrORPMsgChain
	}
	_, err = tx.Exec(ctx, `
UPDATE orp_msg_chain SET last_hash=$3, used_prev=used_prev OR $4, updated_at=now()
WHERE deal_id=$1 AND party=$2`, chain.Deal, chain.Party, chain.Hash, chain.Prev != "")
	return err
}

// ORPSaved is the reply that should be written. Reused means an earlier
// commit already stored this party id and the same content.
type ORPSaved struct {
	Status int
	Reply  []byte
	Reused bool
}

// LookupORPMessage reads a stored reply. found is false when the id is new.
// A different hash returns ErrORPReplay.
func (d *DB) LookupORPMessage(ctx context.Context, party, id, hash string) (ORPSaved, bool, error) {
	var storedHash string
	var saved ORPSaved
	err := d.Pool.QueryRow(ctx, `
SELECT body_hash, status, reply
FROM orp_messages
WHERE party=$1 AND message_id=$2`, party, id).Scan(&storedHash, &saved.Status, &saved.Reply)
	if errors.Is(err, pgx.ErrNoRows) {
		return ORPSaved{}, false, nil
	}
	if err != nil {
		return ORPSaved{}, false, err
	}
	if storedHash != hash {
		return ORPSaved{}, true, ErrORPReplay
	}
	saved.Reused = true
	return saved, true, nil
}

// CommitORP stores the reply and its effect in one transaction.
// A concurrent writer that already stored the same content returns that reply.
func (d *DB) CommitORP(ctx context.Context, rec ORPRecord, effect ORPEffect) (ORPSaved, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return ORPSaved{}, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
INSERT INTO orp_messages(party, message_id, body_hash, status, reply)
VALUES($1,$2,$3,$4,$5)
ON CONFLICT (party, message_id) DO NOTHING`, rec.Party, rec.ID, rec.Hash, rec.Status, rec.Reply)
	if err != nil {
		return ORPSaved{}, err
	}
	if tag.RowsAffected() == 0 {
		var storedHash string
		var saved ORPSaved
		err = tx.QueryRow(ctx, `
SELECT body_hash, status, reply
FROM orp_messages
WHERE party=$1 AND message_id=$2`, rec.Party, rec.ID).Scan(&storedHash, &saved.Status, &saved.Reply)
		if err != nil {
			return ORPSaved{}, err
		}
		if storedHash != rec.Hash {
			return ORPSaved{}, ErrORPReplay
		}
		saved.Reused = true
		return saved, nil
	}
	if d.ORPBeforeEffect != nil {
		if err = d.ORPBeforeEffect(ctx); err != nil {
			return ORPSaved{}, err
		}
	}
	if err = applyORPEffect(ctx, tx, effect); err != nil {
		return ORPSaved{}, err
	}
	if d.ORPBeforeCommit != nil {
		if err = d.ORPBeforeCommit(ctx); err != nil {
			return ORPSaved{}, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return ORPSaved{}, err
	}
	return ORPSaved{Status: rec.Status, Reply: rec.Reply}, nil
}

func applyORPEffect(ctx context.Context, tx pgx.Tx, effect ORPEffect) error {
	if effect.MsgChain != nil {
		if err := applyORPMsgChain(ctx, tx, effect.MsgChain); err != nil {
			return err
		}
	}
	if effect.Offer != nil {
		offer := effect.Offer
		if _, err := tx.Exec(ctx, `
INSERT INTO orp_offers(id, owner_id, party, terms, terms_hash, deal_limit, created_at, listed, waiting)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, offer.ID, offer.OwnerID, offer.Party, offer.Terms, offer.TermsHash, offer.Limit, offer.CreatedAt, offer.Listed, nullJSON(offer.Waiting)); err != nil {
			return err
		}
	}
	if effect.Deal != nil {
		deal := effect.Deal
		if _, err := tx.Exec(ctx, `
INSERT INTO orp_deals(
    id, offer_id, offerer_owner, acceptor_owner, offerer_party, acceptor_party,
    terms, terms_hash, state, waiting, obligations, bound, updated_at, created_at, parties
) VALUES(
    $1, NULLIF($2,''), NULLIF($3,'')::uuid, $4::uuid, $5, $6,
    $7, $8, $9, $10, $11, $12, $13, $14, $15
)`, deal.ID, deal.OfferID, deal.OffererOwner, deal.AcceptorOwner, deal.OffererParty, deal.AcceptorParty,
			deal.Terms, deal.TermsHash, deal.State, nullJSON(deal.Waiting), JSONList(deal.Obligations), JSONList(deal.Bound), deal.UpdatedAt, deal.CreatedAt, nullJSON(deal.Parties)); err != nil {
			return err
		}
	}
	if effect.RevokeObligationID != "" {
		if err := revokeLockedObligation(ctx, tx, effect); err != nil {
			return err
		}
	} else if effect.UpdateDealID != "" && len(effect.UpdateObligations) > 0 {
		if err := applyGuardedObligations(ctx, tx, effect); err != nil {
			return err
		}
	}
	if effect.ManyUpdate != nil {
		deal := effect.ManyUpdate
		if effect.ManyExpectHash == "" {
			return errors.New("orp many effect")
		}
		tag, err := tx.Exec(ctx, `
UPDATE orp_deals SET
    offerer_owner = NULLIF($2, '')::uuid,
    acceptor_owner = $3::uuid,
    offerer_party = $4,
    acceptor_party = $5,
    terms = $6,
    terms_hash = $7,
    state = $8,
    waiting = $9,
    obligations = $10,
    bound = $11,
    parties = $12,
    updated_at = $13
WHERE id = $1 AND terms_hash = $14 AND updated_at = $15
  AND ($16 = '' OR (state = 'awaiting' AND waiting->>'escalation' = $16))`,
			deal.ID, deal.OffererOwner, deal.AcceptorOwner, deal.OffererParty, deal.AcceptorParty,
			deal.Terms, deal.TermsHash, deal.State, nullJSON(deal.Waiting), JSONList(deal.Obligations), JSONList(deal.Bound),
			nullJSON(deal.Parties), deal.UpdatedAt, effect.ManyExpectHash, effect.ManyExpectAt, effect.ExpectEscalation)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrORPState
		}
	}
	if effect.OfferUpdate != nil {
		offer := effect.OfferUpdate
		tag, err := tx.Exec(ctx, `
UPDATE orp_offers SET terms=$2, terms_hash=$3, listed=$4, created_at=$5
WHERE id=$1 AND owner_id=$6::uuid`, offer.ID, offer.Terms, offer.TermsHash, offer.Listed, offer.CreatedAt, offer.OwnerID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrORPState
		}
	}
	if effect.DisputeWithdrawFrom != "" {
		if effect.UpdateDealID == "" {
			return errors.New("orp dispute effect")
		}
		if err := requireDisputeOpener(ctx, tx, effect.UpdateDealID, effect.DisputeWithdrawFrom); err != nil {
			return err
		}
	}
	if effect.ListingDecision != nil {
		if err := applyORPListingDecision(ctx, tx, *effect.ListingDecision); err != nil {
			return err
		}
	}
	if effect.UpdateState != "" {
		if effect.UpdateDealID == "" || len(effect.UpdateFrom) == 0 {
			return errors.New("orp state effect")
		}
		tag, err := tx.Exec(ctx, `
UPDATE orp_deals SET state=$2, updated_at=$3,
  waiting = CASE WHEN $5 THEN NULL ELSE COALESCE($6, waiting) END,
  terms = COALESCE($7, terms), terms_hash = COALESCE($8, terms_hash)
WHERE id=$1 AND state=ANY($4)
  AND ($9 = '' OR waiting->>'escalation' = $9)
  AND ($10::timestamptz IS NULL OR updated_at <= $10)`, effect.UpdateDealID, effect.UpdateState, effect.UpdatedAt, effect.UpdateFrom, effect.ClearWaiting, nullJSON(effect.UpdateWaiting), nullJSON(effect.UpdateTerms), nilOrString(effect.UpdateTermsHash), effect.ExpectEscalation, nilTime(effect.DisputeCutoff))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrORPState
		}
	}
	if effect.Space != nil {
		sp := effect.Space
		if _, err := tx.Exec(ctx, `
INSERT INTO orp_spaces(id, owner_id, party, space, listed, withdrawn_at, updated_at, waiting)
VALUES($1,$2::uuid,$3,$4,$5,NULL,$6,$7)
ON CONFLICT (owner_id, id) DO UPDATE
SET space=$4, listed=$5, withdrawn_at=NULL, updated_at=$6, waiting=$7, approval_denied=false`, sp.ID, sp.OwnerID, sp.Party, sp.Space, sp.Listed, effect.UpdatedAt, nullJSON(sp.Waiting)); err != nil {
			return err
		}
	}
	if effect.SpaceWithdraw != nil {
		if _, err := tx.Exec(ctx, `
UPDATE orp_spaces SET withdrawn_at=$3, listed=false, updated_at=$3, waiting=NULL
WHERE owner_id=$1::uuid AND id=$2 AND withdrawn_at IS NULL`, effect.SpaceWithdraw.OwnerID, effect.SpaceWithdraw.ID, effect.UpdatedAt); err != nil {
			return err
		}
	}
	for _, item := range effect.Inbox {
		if item.OwnerID == "" || len(item.Message) == 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO orp_inbox(owner_id, message) VALUES($1,$2)`, item.OwnerID, item.Message); err != nil {
			return err
		}
	}
	return nil
}

// revokeLockedObligation applies SPEC §15.1 to the locked deal row.
// Work already verified stays verified. The obligor is read again from the
// locked terms, and the write matches the row the handler read.
func revokeLockedObligation(ctx context.Context, tx pgx.Tx, effect ORPEffect) error {
	if effect.UpdateDealID == "" || effect.Sender == "" {
		return errors.New("orp obligation effect")
	}
	var state, offerer, acceptor string
	var obligations, terms, parties []byte
	var fresh bool
	err := tx.QueryRow(ctx, `
SELECT state, obligations, terms, parties, offerer_party, acceptor_party, updated_at = $2
FROM orp_deals WHERE id=$1 FOR UPDATE`, effect.UpdateDealID, effect.ExpectUpdatedAt).Scan(
		&state, &obligations, &terms, &parties, &offerer, &acceptor, &fresh)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrORPState
	}
	if err != nil {
		return err
	}
	if !fresh || state != "active" {
		return ErrORPState
	}
	deal := ORPDeal{
		ID: effect.UpdateDealID, State: state, Terms: terms, Parties: parties,
		OffererParty: offerer, AcceptorParty: acceptor, Obligations: obligations,
	}
	obligor, ok := ObligationObligor(deal, effect.RevokeObligationID)
	if !ok || obligor != effect.Sender {
		return ErrORPNotObligor
	}
	next, err := revokedObligation(obligations, effect.RevokeObligationID)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
UPDATE orp_deals SET obligations=$2, updated_at=$3
WHERE id=$1 AND state='active' AND updated_at=$4`, effect.UpdateDealID, JSONList(next), effect.UpdatedAt, effect.ExpectUpdatedAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrORPState
	}
	return nil
}

// ObligationObligor is the party who must perform obligationID.
// ok is false when the terms do not name exactly one party on this deal.
func ObligationObligor(deal ORPDeal, obligationID string) (string, bool) {
	if obligationID == "" {
		return "", false
	}
	var terms map[string]any
	if json.Unmarshal(deal.Terms, &terms) != nil {
		return "", false
	}
	raw, _ := terms["obligations"].([]any)
	var by string
	found := 0
	for _, item := range raw {
		obj, _ := item.(map[string]any)
		if obj == nil || obj["id"] != obligationID {
			continue
		}
		found++
		by, _ = obj["by"].(string)
	}
	if found != 1 || by == "" {
		return "", false
	}
	if len(deal.Parties) == 0 || string(deal.Parties) == "null" {
		switch by {
		case "offerer":
			if deal.OffererParty == "" {
				return "", false
			}
			return deal.OffererParty, true
		case "acceptor":
			if deal.AcceptorParty == "" {
				return "", false
			}
			return deal.AcceptorParty, true
		default:
			if strings.HasPrefix(by, "orp:") && (by == deal.OffererParty || by == deal.AcceptorParty) {
				return by, true
			}
			return "", false
		}
	}
	doc, err := orp.DecodeMany(deal.Parties)
	if err != nil {
		return "", false
	}
	if strings.HasPrefix(by, "orp:") {
		n := 0
		for _, seat := range doc.Seats {
			if seat.ID == by {
				n++
			}
		}
		if n == 1 {
			return by, true
		}
		return "", false
	}
	match := ""
	n := 0
	for _, seat := range doc.Seats {
		if seat.Role == by && seat.ID != "" {
			n++
			match = seat.ID
		}
	}
	if n != 1 {
		return "", false
	}
	return match, true
}

// applyGuardedObligations writes an obligation snapshot only when the locked
// row is still active at ExpectUpdatedAt. A verified or revoked obligation
// in that row must stay as stored, including its receipt.
func applyGuardedObligations(ctx context.Context, tx pgx.Tx, effect ORPEffect) error {
	if effect.ExpectUpdatedAt.IsZero() {
		return errors.New("orp obligation effect")
	}
	var state string
	var obligations []byte
	var fresh bool
	err := tx.QueryRow(ctx, `
SELECT state, obligations, updated_at = $2
FROM orp_deals WHERE id=$1 FOR UPDATE`, effect.UpdateDealID, effect.ExpectUpdatedAt).Scan(&state, &obligations, &fresh)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrORPState
	}
	if err != nil {
		return err
	}
	if !fresh || state != "active" || !keepsTerminalObligations(obligations, effect.UpdateObligations) {
		return ErrORPState
	}
	tag, err := tx.Exec(ctx, `
UPDATE orp_deals SET obligations=$2, updated_at=$3
WHERE id=$1 AND state='active' AND updated_at=$4`, effect.UpdateDealID, JSONList(effect.UpdateObligations), effect.UpdatedAt, effect.ExpectUpdatedAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrORPState
	}
	return nil
}

func keepsTerminalObligations(locked, next json.RawMessage) bool {
	var current, proposed []map[string]any
	if json.Unmarshal(locked, &current) != nil || json.Unmarshal(next, &proposed) != nil {
		return false
	}
	byID := map[string]map[string]any{}
	for _, row := range proposed {
		id, _ := row["id"].(string)
		if id == "" {
			return false
		}
		if _, dup := byID[id]; dup {
			return false
		}
		byID[id] = row
	}
	for _, row := range current {
		state, _ := row["state"].(string)
		if state != "verified" && state != "revoked" {
			continue
		}
		id, _ := row["id"].(string)
		got, ok := byID[id]
		if !ok || got["state"] != state {
			return false
		}
		if receipt, exists := row["receipt"]; exists && got["receipt"] != receipt {
			return false
		}
	}
	return true
}

func revokedObligation(raw json.RawMessage, obligationID string) (json.RawMessage, error) {
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	found := 0
	for i := range rows {
		if rows[i]["id"] != obligationID {
			continue
		}
		found++
		state, _ := rows[i]["state"].(string)
		if state != "" && state != "pending" && state != "claimed" {
			return nil, ErrORPState
		}
		rows[i]["state"] = "revoked"
	}
	if found != 1 {
		return nil, ErrORPState
	}
	return json.Marshal(rows)
}

// requireDisputeOpener enforces SPEC §15.2 inside the deal lock.
// The opener is the party on the newest unmatched dispute open in orp_inbox.
// Two opens, a missing history, or a sender who is not that party fails closed.
func requireDisputeOpener(ctx context.Context, tx pgx.Tx, dealID, sender string) error {
	var offerer, acceptor string
	var parties []byte
	err := tx.QueryRow(ctx, `
SELECT offerer_party, acceptor_party, parties
FROM orp_deals WHERE id=$1 FOR UPDATE`, dealID).Scan(&offerer, &acceptor, &parties)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrORPState
	}
	if err != nil {
		return err
	}
	deal := ORPDeal{ID: dealID, OffererParty: offerer, AcceptorParty: acceptor, Parties: parties}
	rows, err := tx.Query(ctx, `
SELECT message
FROM orp_inbox
WHERE COALESCE(message->>'deal', message->>'Deal') = $1
  AND COALESCE(message->>'type', message->>'Type') = 'dispute'
ORDER BY id`, dealID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var messages []json.RawMessage
	for rows.Next() {
		var message json.RawMessage
		if err = rows.Scan(&message); err != nil {
			return err
		}
		messages = append(messages, message)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	opener, open, ambiguous := replayDisputeOpener(deal, messages)
	if ambiguous {
		return ErrORPOpenerUnknown
	}
	if !open {
		return ErrORPState
	}
	if !partyOnORPDeal(deal, opener) {
		return ErrORPOpenerUnknown
	}
	if opener != sender {
		return ErrORPNotOpener
	}
	return nil
}

func replayDisputeOpener(deal ORPDeal, messages []json.RawMessage) (opener string, open, ambiguous bool) {
	if len(messages) == 0 {
		return "", false, true
	}
	// Message ids are unique per sender, not across parties. The same id from
	// two parties is two facts. respond does not name or clear the opener,
	// including a respond that is stored after withdraw.
	type fact struct{ action, from string }
	seen := map[string]fact{}
	var order []string
	sawOpen := false
	for _, raw := range messages {
		id, action, from, ok := disputeFact(raw)
		if !ok {
			return "", false, true
		}
		host, opaque, hostOK := orp.SplitParty(from)
		if action == "resolve" && hostOK && opaque == "host" &&
			(orp.HostParty(host) == from) {
			// The host writes this fact only in the transaction that ends a
			// dispute. No bearer can store an incoming resolve in the inbox.
			seen, order, sawOpen = map[string]fact{}, nil, false
			continue
		}
		if !partyOnORPDeal(deal, from) {
			return "", false, true
		}
		if action == "respond" {
			continue
		}
		key := from + "\x00" + id
		if prev, exists := seen[key]; exists {
			if prev.action != action || prev.from != from {
				return "", false, true
			}
			continue
		}
		seen[key] = fact{action: action, from: from}
		order = append(order, key)
	}
	for _, key := range order {
		ev := seen[key]
		switch ev.action {
		case "open":
			if open {
				return "", false, true
			}
			sawOpen = true
			opener = ev.from
			open = true
		case "withdraw":
			if !open {
				return "", false, true
			}
			opener = ""
			open = false
		default:
			return "", false, true
		}
	}
	if !sawOpen {
		return "", false, true
	}
	return opener, open, false
}

func disputeFact(raw json.RawMessage) (id, action, from string, ok bool) {
	var obj map[string]any
	if json.Unmarshal(raw, &obj) != nil {
		return "", "", "", false
	}
	id, ok = oneString(obj, "id", "ID")
	if !ok {
		return "", "", "", false
	}
	from, ok = oneString(obj, "from", "From")
	if !ok {
		return "", "", "", false
	}
	typ, typOK := oneString(obj, "type", "Type")
	if !typOK || typ != "dispute" {
		return "", "", "", false
	}
	body, bodyOK := oneObject(obj, "body", "Body")
	if !bodyOK {
		return "", "", "", false
	}
	action, _ = body["action"].(string)
	if action == "" {
		return "", "", "", false
	}
	return id, action, from, true
}

func oneString(obj map[string]any, lower, upper string) (string, bool) {
	lowerValue, lowerOK := obj[lower].(string)
	upperValue, upperOK := obj[upper].(string)
	switch {
	case lowerOK && upperOK && lowerValue != "" && upperValue != "" && lowerValue != upperValue:
		return "", false
	case lowerOK && lowerValue != "":
		return lowerValue, true
	case upperOK && upperValue != "":
		return upperValue, true
	default:
		return "", false
	}
}

func oneObject(obj map[string]any, lower, upper string) (map[string]any, bool) {
	lowerValue, lowerOK := obj[lower].(map[string]any)
	upperValue, upperOK := obj[upper].(map[string]any)
	switch {
	case lowerOK && upperOK:
		left, _ := lowerValue["action"].(string)
		right, _ := upperValue["action"].(string)
		if left != right {
			return nil, false
		}
		return lowerValue, true
	case lowerOK:
		return lowerValue, true
	case upperOK:
		return upperValue, true
	default:
		return nil, false
	}
}

func partyOnORPDeal(deal ORPDeal, party string) bool {
	if party == "" {
		return false
	}
	if len(deal.Parties) == 0 || string(deal.Parties) == "null" {
		return party == deal.OffererParty || party == deal.AcceptorParty
	}
	doc, err := orp.DecodeMany(deal.Parties)
	if err != nil {
		return false
	}
	n := 0
	for _, seat := range doc.Seats {
		if seat.ID == party {
			n++
		}
	}
	return n == 1
}

func nullJSON(raw json.RawMessage) any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return raw
}

func nilOrString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// JSONList is the stored form of a NOT NULL JSONB list.
// json.Marshal of a nil slice is null, and nullJSON turns that into SQL NULL.
// bound and obligations are NOT NULL, so an empty list is stored as [].
// terms, reply, and inbox message are NOT NULL objects and are written as given.
// waiting and parties are nullable and stay on nullJSON, which keeps SQL NULL.
func JSONList(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return json.RawMessage(`[]`)
	}
	return raw
}

// GetORPOffer reads one standing offer.
func (d *DB) GetORPOffer(ctx context.Context, id string) (ORPOffer, bool, error) {
	var offer ORPOffer
	err := d.Pool.QueryRow(ctx, `
SELECT id, owner_id::text, party, terms, terms_hash, deal_limit, created_at, listed
FROM orp_offers WHERE id=$1 AND listed`, id).Scan(&offer.ID, &offer.OwnerID, &offer.Party, &offer.Terms, &offer.TermsHash, &offer.Limit, &offer.CreatedAt, &offer.Listed)
	if errors.Is(err, pgx.ErrNoRows) {
		return ORPOffer{}, false, nil
	}
	if err != nil {
		return ORPOffer{}, false, err
	}
	return offer, true, nil
}

// GetORPOfferOwned reads one offer for its maker, including an unlisted row.
func (d *DB) GetORPOfferOwned(ctx context.Context, id, ownerID string) (ORPOffer, bool, error) {
	var offer ORPOffer
	err := d.Pool.QueryRow(ctx, `
SELECT id, owner_id::text, party, terms, terms_hash, deal_limit, created_at, listed
FROM orp_offers WHERE id=$1 AND owner_id=$2::uuid`, id, ownerID).Scan(
		&offer.ID, &offer.OwnerID, &offer.Party, &offer.Terms, &offer.TermsHash, &offer.Limit, &offer.CreatedAt, &offer.Listed)
	if errors.Is(err, pgx.ErrNoRows) {
		return ORPOffer{}, false, nil
	}
	if err != nil {
		return ORPOffer{}, false, err
	}
	return offer, true, nil
}

// RecordORPClick attributes one live tracked redirect and returns where it goes.
// found is false for an unknown token. The row stores the class and the split
// of that click. A later click records its own split and does not add those
// percents onto an earlier click. The first human click that meets a place
// obligation whose proof includes link marks that obligation verified and
// writes one receipt. A bot, preview, test, or repeat click does not.
// Verification runs only when the deal is active and the place obligation is
// pending or claimed. record is false for HEAD. A deal that is not active
// redirects and writes nothing. A human click less than ORPRepeatWindow after
// the previous counted click on the same entry is stored as repeat and is not
// counted. It does not store an address, a user agent, or a referrer. No new
// column is required: the obligation list and the inbox already hold the receipt.
func (d *DB) RecordORPClick(ctx context.Context, token, class, clickID string, at time.Time, record bool, identity ORPClientIdentity) (destination, param, alias string, found bool, err error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return "", "", "", false, err
	}
	defer tx.Rollback(ctx)
	var id, state string
	var parties, trackingRaw, obligationsRaw, termsRaw []byte
	var offererOwner, offererParty, acceptorOwner, acceptorParty *string
	err = tx.QueryRow(ctx, `
SELECT id, state, parties, tracking, obligations, terms,
       offerer_owner::text, offerer_party, acceptor_owner::text, acceptor_party
FROM orp_deals
WHERE parties->'tracking' @> jsonb_build_array(jsonb_build_object('token', $1::text))
   OR tracking->'tracking' @> jsonb_build_array(jsonb_build_object('token', $1::text))
FOR UPDATE`, token).Scan(&id, &state, &parties, &trackingRaw, &obligationsRaw, &termsRaw,
		&offererOwner, &offererParty, &acceptorOwner, &acceptorParty)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", false, nil
	}
	if err != nil {
		return "", "", "", false, err
	}
	// A 0.4 deal keeps tracking inside parties; a 0.3 deal in the tracking
	// column. Both hold the same document shape, so one pipeline serves both.
	var raw []byte
	column := ""
	for _, candidate := range []struct {
		col string
		doc []byte
	}{{"parties", parties}, {"tracking", trackingRaw}} {
		if len(candidate.doc) == 0 {
			continue
		}
		var probe struct {
			Tracking []struct {
				Token string `json:"token"`
			} `json:"tracking"`
		}
		if json.Unmarshal(candidate.doc, &probe) != nil {
			continue
		}
		for _, e := range probe.Tracking {
			if e.Token == token {
				raw, column = candidate.doc, candidate.col
			}
		}
		if column != "" {
			break
		}
	}
	if column == "" {
		return "", "", "", false, nil
	}
	var doc struct {
		Seats []struct {
			ID    string         `json:"id"`
			Owner string         `json:"owner"`
			Terms map[string]any `json:"terms"`
		} `json:"seats"`
		Tracking []struct {
			Obligation  string `json:"obligation"`
			Token       string `json:"token"`
			Destination string `json:"destination"`
			Status      string `json:"status"`
			Param       string `json:"param"`
			Alias       string `json:"alias"`
		} `json:"tracking"`
		Clicks []json.RawMessage `json:"clicks"`
	}
	if err = json.Unmarshal(raw, &doc); err != nil {
		return "", "", "", false, err
	}
	var entry *struct {
		Obligation  string `json:"obligation"`
		Token       string `json:"token"`
		Destination string `json:"destination"`
		Status      string `json:"status"`
		Param       string `json:"param"`
		Alias       string `json:"alias"`
	}
	for i := range doc.Tracking {
		if doc.Tracking[i].Token == token {
			entry = &doc.Tracking[i]
			break
		}
	}
	if entry == nil {
		return "", "", "", false, nil
	}
	destination, param, alias = entry.Destination, entry.Param, entry.Alias
	if param == "" {
		param = "via"
	}
	if entry.Status != "live" {
		return destination, param, alias, true, nil
	}
	// HEAD is class preview. A deal that is not active, including one that
	// returned to pending after a required party left, redirects and writes nothing.
	if !record || state != "active" {
		return destination, param, alias, true, nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	at = at.UTC()
	var own bool
	if identity.OwnerID != "" || identity.IPHash != "" || identity.AgentHash != "" {
		owners := make([]string, 0, len(doc.Seats)+2)
		for _, owner := range []*string{offererOwner, acceptorOwner} {
			if owner != nil {
				owners = append(owners, *owner)
			}
		}
		for _, seat := range doc.Seats {
			owners = append(owners, seat.Owner)
		}
		err = tx.QueryRow(ctx, `
SELECT EXISTS (
    SELECT 1 FROM unnest($1::text[]) AS party(owner)
    WHERE orp_actor_overlap(NULLIF(owner,'')::uuid, NULLIF($2,'')::uuid, NULLIF($3,''), NULLIF($4,'')) IS NOT NULL
)`, owners, identity.OwnerID, identity.IPHash, identity.AgentHash).Scan(&own)
		if err != nil {
			return "", "", "", false, err
		}
		if own {
			class = "test"
		}
	}
	class = repeatClass(doc.Clicks, entry.Obligation, class, at)
	shares := make([]any, 0)
	for _, seat := range doc.Seats {
		if len(seat.Terms) == 0 {
			continue
		}
		share := map[string]any{"party": seat.ID}
		kept := false
		if raw, ok := seat.Terms["percent"]; ok {
			if n, ok := jsonWhole(raw); ok {
				share["percent"] = n
				kept = true
			}
		}
		if amount, ok := seat.Terms["amount"].(map[string]any); ok {
			if n, ok := jsonWhole(amount["amount_minor"]); ok {
				share["amount_minor"] = n
				kept = true
			}
			if currency, _ := amount["currency"].(string); currency != "" {
				share["currency"] = currency
			}
		}
		if kept {
			shares = append(shares, share)
		}
	}
	clickData := map[string]any{
		"id": clickID, "obligation": entry.Obligation, "class": class, "shares": shares,
		"at": at.Format(time.RFC3339Nano),
	}
	if own {
		clickData["own"] = true
	}
	click, err := json.Marshal(clickData)
	if err != nil {
		return "", "", "", false, err
	}
	doc.Clicks = append(doc.Clicks, click)
	var stored map[string]any
	if err = json.Unmarshal(raw, &stored); err != nil {
		return "", "", "", false, err
	}
	clicks := make([]any, 0, len(doc.Clicks))
	for _, item := range doc.Clicks {
		var one any
		if err = json.Unmarshal(item, &one); err != nil {
			return "", "", "", false, err
		}
		clicks = append(clicks, one)
	}
	stored["clicks"] = clicks
	receiptID, nextObligations, receiptBody := linkReceipt(termsRaw, obligationsRaw, clicks, entry.Obligation, class, state, at)
	if receiptID != "" {
		receipts, _ := stored["link_receipts"].([]any)
		stored["link_receipts"] = append(receipts, map[string]any{
			"obligation":  entry.Obligation,
			"id":          receiptID,
			"method":      "link",
			"verified_at": at.Format(time.RFC3339),
		})
	}
	raw, err = json.Marshal(stored)
	if err != nil {
		return "", "", "", false, err
	}
	if receiptID == "" {
		if _, err = tx.Exec(ctx, `UPDATE orp_deals SET `+column+`=$2 WHERE id=$1`, id, raw); err != nil {
			return "", "", "", false, err
		}
	} else {
		if at.IsZero() {
			at = time.Now().UTC()
		}
		if _, err = tx.Exec(ctx, `UPDATE orp_deals SET `+column+`=$2, obligations=$3, updated_at=$4 WHERE id=$1`, id, raw, JSONList(nextObligations), at.UTC()); err != nil {
			return "", "", "", false, err
		}
		host := ""
		if len(doc.Seats) > 0 {
			host = hostPartyFromSeat(doc.Seats[0].ID)
		}
		for _, seat := range doc.Seats {
			if seat.Owner == "" || host == "" {
				continue
			}
			message, err := json.Marshal(map[string]any{
				"orp": "0.4", "type": "receipt", "id": receiptID, "ts": at.UTC().Format(time.RFC3339),
				"from": host, "to": seat.ID, "deal": id, "body": receiptBody,
			})
			if err != nil {
				return "", "", "", false, err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO orp_inbox(owner_id, message) VALUES($1,$2)`, seat.Owner, message); err != nil {
				return "", "", "", false, err
			}
		}
		// A 0.3 deal has no seats; the receipt reaches both owners directly.
		if len(doc.Seats) == 0 {
			host = hostPartyFromSeat(oneStr(offererParty))
			for _, dest := range []struct {
				owner, party *string
			}{{offererOwner, offererParty}, {acceptorOwner, acceptorParty}} {
				if dest.owner == nil || dest.party == nil || host == "" {
					continue
				}
				message, err := json.Marshal(map[string]any{
					"orp": "0.3", "type": "receipt", "id": receiptID, "ts": at.UTC().Format(time.RFC3339),
					"from": host, "to": *dest.party, "deal": id, "body": receiptBody,
				})
				if err != nil {
					return "", "", "", false, err
				}
				if _, err = tx.Exec(ctx, `INSERT INTO orp_inbox(owner_id, message) VALUES($1::uuid,$2)`, *dest.owner, message); err != nil {
					return "", "", "", false, err
				}
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return "", "", "", false, err
	}
	return destination, param, alias, true, nil
}

// repeatClass stores a human click as repeat when it falls inside
// ORPRepeatWindow of the previous counted click on the same obligation.
// Only class human anchors the window. A clock that moves backward counts.
func repeatClass(clicks []json.RawMessage, obligation, class string, at time.Time) string {
	if class != "human" {
		return class
	}
	var latest time.Time
	found := false
	for _, raw := range clicks {
		var row struct {
			Obligation string `json:"obligation"`
			Class      string `json:"class"`
			At         string `json:"at"`
		}
		if json.Unmarshal(raw, &row) != nil || row.Class != "human" || row.Obligation != obligation || row.At == "" {
			continue
		}
		prev, err := time.Parse(time.RFC3339Nano, row.At)
		if err != nil {
			continue
		}
		if !found || prev.After(latest) {
			latest = prev
			found = true
		}
	}
	if !found {
		return class
	}
	delta := at.Sub(latest)
	if delta >= 0 && delta < ORPRepeatWindow {
		return "repeat"
	}
	return class
}

// linkReceipt verifies a place obligation once the human clicks reach its
// target. The default target is the first human click. The deal must be
// active, and the stored obligation must be pending or claimed. failed,
// partial, verified, and any other state stay as they are, with no receipt.
func linkReceipt(termsRaw, obligationsRaw []byte, clicks []any, obligation, class, dealState string, at time.Time) (receiptID string, obligations json.RawMessage, body map[string]any) {
	if class != "human" || dealState != "active" {
		return "", nil, nil
	}
	var terms map[string]any
	if json.Unmarshal(termsRaw, &terms) != nil {
		return "", nil, nil
	}
	spec := obligationSpec(terms, obligation)
	if spec["action"] != "place" || !proofIncludes(spec, "link") {
		return "", nil, nil
	}
	humans := 0
	for _, item := range clicks {
		row, _ := item.(map[string]any)
		if row["class"] == "human" && row["obligation"] == obligation {
			humans++
		}
	}
	target := 1
	if n, ok := jsonWhole(spec["clicks"]); ok && n > 0 {
		target = n
	}
	if humans < target {
		return "", nil, nil
	}
	var rows []map[string]any
	if json.Unmarshal(obligationsRaw, &rows) != nil {
		return "", nil, nil
	}
	found := false
	for i := range rows {
		if rows[i]["id"] != obligation {
			continue
		}
		stored, _ := rows[i]["state"].(string)
		if stored != "pending" && stored != "claimed" {
			return "", nil, nil
		}
		found = true
		rows[i]["state"] = "verified"
		rows[i]["receipt"] = newReceiptID()
		receiptID, _ = rows[i]["receipt"].(string)
		break
	}
	if !found || receiptID == "" {
		return "", nil, nil
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return "", nil, nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	body = map[string]any{
		"obligation": obligation,
		"result":     "verified",
		"method":     "link",
		"at":         at.UTC().Format(time.RFC3339),
		"found":      map[string]any{"link": true, "clicks": humans},
	}
	return receiptID, raw, body
}

func obligationSpec(terms map[string]any, id string) map[string]any {
	raw, _ := terms["obligations"].([]any)
	for _, item := range raw {
		obj, _ := item.(map[string]any)
		if obj["id"] == id {
			return obj
		}
	}
	return nil
}

func proofIncludes(spec map[string]any, method string) bool {
	raw, _ := spec["proof"].([]any)
	for _, item := range raw {
		if item == method {
			return true
		}
	}
	return false
}

func newReceiptID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "m_host_fallbackrc"
	}
	return "m_host_" + hex.EncodeToString(buf[:])
}

func hostPartyFromSeat(seatID string) string {
	rest := strings.TrimPrefix(seatID, "orp:")
	i := strings.LastIndex(rest, "/")
	if i <= 0 {
		return ""
	}
	return "orp:" + rest[:i] + "/host"
}

func oneStr(ptr *string) string {
	if ptr == nil {
		return ""
	}
	return *ptr
}

func jsonWhole(value any) (int, bool) {
	switch n := value.(type) {
	case float64:
		if n != float64(int(n)) {
			return 0, false
		}
		return int(n), true
	case int:
		return n, true
	case json.Number:
		v, err := n.Int64()
		if err != nil {
			return 0, false
		}
		return int(v), true
	default:
		return 0, false
	}
}

// ListORPOffers returns the newest listed standing offers.
func (d *DB) ListORPOffers(ctx context.Context, limit int) ([]ORPOffer, error) {
	return d.ListORPOffersForDiscovery(ctx, limit, false)
}

// ListORPOffersForDiscovery returns standing offers for matching.
// includePending adds offers still waiting on the owner. Those stay
// unacceptable until listed. Withdrawn rows do not exist on this table.
func (d *DB) ListORPOffersForDiscovery(ctx context.Context, limit int, includePending bool) ([]ORPOffer, error) {
	if limit <= 0 {
		limit = 50
	}
	query := `
SELECT id, owner_id::text, party, terms, terms_hash, deal_limit, created_at, listed
FROM orp_offers
WHERE listed
ORDER BY created_at DESC
LIMIT $1`
	if includePending {
		query = `
SELECT id, owner_id::text, party, terms, terms_hash, deal_limit, created_at, listed
FROM orp_offers
WHERE NOT approval_denied
ORDER BY listed DESC, created_at DESC
LIMIT $1`
	}
	rows, err := d.Pool.Query(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ORPOffer{}
	for rows.Next() {
		var offer ORPOffer
		if err = rows.Scan(&offer.ID, &offer.OwnerID, &offer.Party, &offer.Terms, &offer.TermsHash, &offer.Limit, &offer.CreatedAt, &offer.Listed); err != nil {
			return nil, err
		}
		out = append(out, offer)
	}
	return out, rows.Err()
}

// CountOpenORPDeals counts deals that still occupy the party's open-deal limit.
func (d *DB) CountOpenORPDeals(ctx context.Context, ownerID string) (int, error) {
	var n int
	err := d.Pool.QueryRow(ctx, `
SELECT COUNT(*) FROM orp_deals
WHERE state IN ('proposed','awaiting','active','pending')
  AND (
    (parties IS NULL AND (offerer_owner=$1::uuid OR acceptor_owner=$1::uuid))
    OR (parties IS NOT NULL AND parties->'seats' @> jsonb_build_array(jsonb_build_object('owner', $1::text)))
  )`, ownerID).Scan(&n)
	return n, err
}

// OpenORPDealForOffer reports an open deal this acceptor already has for the offer.
func (d *DB) OpenORPDealForOffer(ctx context.Context, offerID, acceptorOwner string) (string, bool, error) {
	var id string
	err := d.Pool.QueryRow(ctx, `
SELECT id FROM orp_deals
WHERE offer_id=$1 AND acceptor_owner=$2::uuid AND state IN ('proposed','awaiting','active','pending')
LIMIT 1`, offerID, acceptorOwner).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return id, true, nil
}

// ORPAcceptStored reports a stored HTTP 200 deal reply from this party for the deal.
// That reply is the counterparty accept. Activate refuses the deal until it exists.
func (d *DB) ORPAcceptStored(ctx context.Context, party, dealID string) (bool, error) {
	var ok bool
	err := d.Pool.QueryRow(ctx, `
SELECT EXISTS(
    SELECT 1 FROM orp_messages
    WHERE party=$1 AND status=200 AND reply->>'type'='deal' AND reply->>'deal'=$2
)`, party, dealID).Scan(&ok)
	return ok, err
}

// ActivateORPDeal moves one awaiting deal to active and stores the snapshots.
// changed is false when the row is no longer awaiting.
// approval is written in this same transaction, and only after the update
// matches one row. A later inbox error rolls the approval back with the deal.
// ActivateORPDeal resolves one awaiting deal to state and stores the snapshots.
// obligations, when set, replaces the obligation rows in the same transaction —
// a held share claim or obligation revoke lands on approval.
// changed is false when the row is no longer awaiting.
func (d *DB) ActivateORPDeal(ctx context.Context, id, state string, bound, obligations json.RawMessage, updated time.Time, inbox []ORPInboxItem, approval *DealApproval, tracking json.RawMessage, expected ...json.RawMessage) (bool, error) {
	var expectedWaiting json.RawMessage
	if len(expected) > 0 {
		expectedWaiting = expected[0]
	}
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
UPDATE orp_deals
SET state=$2, waiting=NULL, bound=$3, updated_at=$4, obligations=COALESCE($5, obligations), tracking=COALESCE($6, tracking)
WHERE id=$1 AND state='awaiting' AND (NOT $8 OR waiting IS NOT DISTINCT FROM $7::jsonb)`, id, state, JSONList(bound), updated, nullJSON(obligations), nullJSON(tracking), nullJSON(expectedWaiting), len(expected) > 0)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != 1 {
		return false, nil
	}
	if err = insertDealApproval(ctx, tx, id, approval); err != nil {
		return false, err
	}
	for _, item := range inbox {
		if item.OwnerID == "" || len(item.Message) == 0 {
			continue
		}
		if _, err = tx.Exec(ctx, `INSERT INTO orp_inbox(owner_id, message) VALUES($1,$2)`, item.OwnerID, item.Message); err != nil {
			return false, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func insertDealApproval(ctx context.Context, tx pgx.Tx, dealID string, row *DealApproval) error {
	if row == nil || row.By == "" || row.OwnerID == "" {
		return nil
	}
	payload, err := json.Marshal(map[string]any{
		"kind": "deal_approval", "deal_id": dealID, "party": row.Party, "step": row.Step, "approved_by": row.By,
	})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO agent_step_approvals(step, owner_id, status, payload, result, decided_at)
VALUES('placement_publish', $1::uuid, 'approved', $2::jsonb, '{"kind":"deal_approval"}'::jsonb, NOW())`, row.OwnerID, payload)
	return err
}

// GetORPDeal reads one deal.
func (d *DB) GetORPDeal(ctx context.Context, id string) (ORPDeal, bool, error) {
	return findORPDeal(d.Pool.QueryRow(ctx, "SELECT "+orpDealSelect+" FROM orp_deals WHERE id=$1", id))
}

// GetORPDealByEscalation reads the deal waiting on this escalation id.
func (d *DB) GetORPDealByEscalation(ctx context.Context, escalation string) (ORPDeal, bool, error) {
	return findORPDeal(d.Pool.QueryRow(ctx, "SELECT "+orpDealSelect+" FROM orp_deals WHERE waiting->>'escalation'=$1", escalation))
}

func findORPDeal(row pgx.Row) (ORPDeal, bool, error) {
	deal, err := scanORPDealRow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return ORPDeal{}, false, nil
	}
	return deal, err == nil, err
}

func (d *DB) ExpiredORPDisputes(ctx context.Context, ownerID string, cutoff time.Time) ([]string, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT id FROM orp_deals
WHERE state='disputed' AND updated_at <= $2
  AND (offerer_owner=$1::uuid OR acceptor_owner=$1::uuid OR
       (parties->'seats') @> jsonb_build_array(jsonb_build_object('owner', $1::text)))
ORDER BY updated_at, id LIMIT 100`, ownerID, cutoff)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// OwnerExists reports whether an agent account id is on this host.
func (d *DB) OwnerExists(ctx context.Context, id string) (bool, error) {
	var ok bool
	err := d.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM owners WHERE id=$1::uuid)`, id).Scan(&ok)
	return ok, err
}

// ListOwnerORPDeals returns deals where the owner holds a seat, newest first.
func (d *DB) ListOwnerORPDeals(ctx context.Context, ownerID string, limit int) ([]ORPDeal, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := d.Pool.Query(ctx, `
SELECT id, offer_id, offerer_owner::text, acceptor_owner::text, offerer_party, acceptor_party,
       terms, terms_hash, state, waiting, obligations, bound, parties, tracking, updated_at, created_at
FROM orp_deals
WHERE
    (parties IS NULL AND (offerer_owner=$1::uuid OR acceptor_owner=$1::uuid))
    OR (parties IS NOT NULL AND parties->'seats' @> jsonb_build_array(jsonb_build_object('owner', $1::text)))
ORDER BY updated_at DESC
LIMIT $2`, ownerID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ORPDeal{}
	for rows.Next() {
		var deal ORPDeal
		var offerID, offererOwner *string
		if err = rows.Scan(
			&deal.ID, &offerID, &offererOwner, &deal.AcceptorOwner, &deal.OffererParty, &deal.AcceptorParty,
			&deal.Terms, &deal.TermsHash, &deal.State, &deal.Waiting, &deal.Obligations, &deal.Bound, &deal.Parties, &deal.Tracking, &deal.UpdatedAt, &deal.CreatedAt,
		); err != nil {
			return nil, err
		}
		if offerID != nil {
			deal.OfferID = *offerID
		}
		if offererOwner != nil {
			deal.OffererOwner = *offererOwner
		}
		out = append(out, deal)
	}
	return out, rows.Err()
}

// ListORPDealsForParty lists deals where the party id sits, oldest first.
func (d *DB) ListORPDealsForParty(ctx context.Context, party string, limit int) ([]ORPDeal, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := d.Pool.Query(ctx, `
SELECT id, offer_id, offerer_owner::text, acceptor_owner::text, offerer_party, acceptor_party,
       terms, terms_hash, state, waiting, obligations, bound, parties, tracking, updated_at, created_at
FROM orp_deals
WHERE
    (parties IS NULL AND (offerer_party=$1 OR acceptor_party=$1))
    OR (parties IS NOT NULL AND parties->'seats' @> jsonb_build_array(jsonb_build_object('party', $1::text)))
ORDER BY created_at ASC
LIMIT $2`, party, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ORPDeal{}
	for rows.Next() {
		var deal ORPDeal
		var offerID, offererOwner *string
		if err = rows.Scan(
			&deal.ID, &offerID, &offererOwner, &deal.AcceptorOwner, &deal.OffererParty, &deal.AcceptorParty,
			&deal.Terms, &deal.TermsHash, &deal.State, &deal.Waiting, &deal.Obligations, &deal.Bound, &deal.Parties, &deal.Tracking, &deal.UpdatedAt, &deal.CreatedAt,
		); err != nil {
			return nil, err
		}
		if offerID != nil {
			deal.OfferID = *offerID
		}
		if offererOwner != nil {
			deal.OffererOwner = *offererOwner
		}
		out = append(out, deal)
	}
	return out, rows.Err()
}

// ListORPDealEvents returns this owner's inbox messages for one deal, oldest first.
func (d *DB) ListORPDealEvents(ctx context.Context, ownerID, dealID string, limit int) ([]json.RawMessage, error) {
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	rows, err := d.Pool.Query(ctx, `
SELECT message
FROM orp_inbox
WHERE owner_id=$1 AND message->>'deal'=$2
ORDER BY id
LIMIT $3`, ownerID, dealID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var message json.RawMessage
		if err = rows.Scan(&message); err != nil {
			return nil, err
		}
		out = append(out, message)
	}
	return out, rows.Err()
}

// ListORPInbox returns messages newer than after, oldest first.
func (d *DB) ListORPInbox(ctx context.Context, ownerID string, after int64, limit int) ([]json.RawMessage, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	rows, err := d.Pool.Query(ctx, `
SELECT id, message
FROM orp_inbox
WHERE owner_id=$1 AND id>$2
ORDER BY id
LIMIT $3`, ownerID, after, limit)
	if err != nil {
		return nil, after, err
	}
	defer rows.Close()
	out := []json.RawMessage{}
	next := after
	for rows.Next() {
		var id int64
		var message json.RawMessage
		if err = rows.Scan(&id, &message); err != nil {
			return nil, after, err
		}
		out = append(out, message)
		next = id
	}
	return out, next, rows.Err()
}

// ListORPSpaces returns listed, not-withdrawn spaces, newest first.
func (d *DB) ListORPSpaces(ctx context.Context, limit int) ([]ORPSpace, error) {
	return d.ListORPSpacesForDiscovery(ctx, limit, false)
}

// ListORPSpacesForDiscovery returns not-withdrawn spaces for matching.
// includePending adds spaces still waiting on the owner. Locators stay in
// the stored JSON; callers strip them before showing another party.
func (d *DB) ListORPSpacesForDiscovery(ctx context.Context, limit int, includePending bool) ([]ORPSpace, error) {
	if limit <= 0 {
		limit = 50
	}
	query := `
SELECT id, owner_id::text, party, space, listed FROM orp_spaces
WHERE listed AND withdrawn_at IS NULL ORDER BY updated_at DESC LIMIT $1`
	if includePending {
		query = `
SELECT id, owner_id::text, party, space, listed FROM orp_spaces
WHERE withdrawn_at IS NULL AND NOT approval_denied ORDER BY listed DESC, updated_at DESC LIMIT $1`
	}
	rows, err := d.Pool.Query(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ORPSpace
	for rows.Next() {
		var sp ORPSpace
		if err = rows.Scan(&sp.ID, &sp.OwnerID, &sp.Party, &sp.Space, &sp.Listed); err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

// GetORPSpace reads one space for its owner (any listing state).
func (d *DB) GetORPSpace(ctx context.Context, ownerID, id string) (ORPSpace, error) {
	var sp ORPSpace
	var withdrawn *time.Time
	err := d.Pool.QueryRow(ctx, `
SELECT id, owner_id::text, party, space, listed, withdrawn_at FROM orp_spaces
WHERE owner_id=$1::uuid AND id=$2`, ownerID, id).Scan(&sp.ID, &sp.OwnerID, &sp.Party, &sp.Space, &sp.Listed, &withdrawn)
	if withdrawn != nil {
		sp.Listed = false
	}
	return sp, err
}

// ListORPSpacesByOwner returns one owner's not-withdrawn spaces for the dashboard.
func (d *DB) ListORPSpacesByOwner(ctx context.Context, ownerID string) ([]ORPSpace, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT id, owner_id::text, party, space, listed FROM orp_spaces
WHERE owner_id=$1::uuid AND withdrawn_at IS NULL ORDER BY updated_at DESC`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ORPSpace
	for rows.Next() {
		var sp ORPSpace
		if err = rows.Scan(&sp.ID, &sp.OwnerID, &sp.Party, &sp.Space, &sp.Listed); err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

// ListORPSpaceOwner marks one space listed after the owner's ask-step approval.
func (d *DB) ListORPSpaceOwner(ctx context.Context, ownerID, id string) (bool, error) {
	tag, err := d.Pool.Exec(ctx, `
UPDATE orp_spaces SET listed=true, updated_at=NOW(), waiting=NULL, approval_denied=false
WHERE owner_id=$1::uuid AND id=$2 AND withdrawn_at IS NULL`, ownerID, id)
	return tag.RowsAffected() == 1, err
}

// OwnerSiteDomain is the claimed site's bare domain for one owner.
func (d *DB) OwnerSiteDomain(ctx context.Context, ownerID string) (string, error) {
	var domain string
	err := d.Pool.QueryRow(ctx, `SELECT s.domain FROM sites s JOIN owners o ON o.site_id=s.id WHERE o.id=$1::uuid`, ownerID).Scan(&domain)
	return domain, err
}

// ListORPOffersByOwner returns one owner's standing offers for the dashboard,
// listed and waiting alike.
func (d *DB) ListORPOffersByOwner(ctx context.Context, ownerID string) ([]ORPOffer, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT id, owner_id::text, party, terms, terms_hash, deal_limit, created_at, listed
FROM orp_offers WHERE owner_id=$1::uuid ORDER BY created_at DESC`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ORPOffer
	for rows.Next() {
		var offer ORPOffer
		if err = rows.Scan(&offer.ID, &offer.OwnerID, &offer.Party, &offer.Terms, &offer.TermsHash, &offer.Limit, &offer.CreatedAt, &offer.Listed); err != nil {
			return nil, err
		}
		out = append(out, offer)
	}
	return out, rows.Err()
}

// ListORPOfferOwner marks one standing offer listed after the owner's
// ask-step approval.
func (d *DB) ListORPOfferOwner(ctx context.Context, ownerID, id string) (bool, error) {
	tag, err := d.Pool.Exec(ctx, `UPDATE orp_offers SET listed=true, waiting=NULL, approval_denied=false WHERE owner_id=$1::uuid AND id=$2`, ownerID, id)
	return tag.RowsAffected() == 1, err
}

// ErrA2ATaskTaken is a task id stored under another owner.
var ErrA2ATaskTaken = errors.New("a2a task id belongs to another owner")

// SaveA2ATask stores one A2A task document, replacing it on the same id
// only when the stored row belongs to the same owner.
func (d *DB) SaveA2ATask(ctx context.Context, taskID, ownerID, sessionID string, doc json.RawMessage) error {
	var owner *string
	if ownerID != "" {
		owner = &ownerID
	}
	tag, err := d.Pool.Exec(ctx, `
INSERT INTO a2a_tasks(task_id, owner_id, session_id, doc) VALUES($1,$2::uuid,$3,$4)
ON CONFLICT(task_id) DO UPDATE SET doc=EXCLUDED.doc, session_id=EXCLUDED.session_id, updated_at=NOW()
WHERE a2a_tasks.owner_id IS NOT DISTINCT FROM EXCLUDED.owner_id`,
		taskID, owner, sessionID, doc)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrA2ATaskTaken
	}
	return nil
}

// A2ATaskOwner returns the owner stored for a task id, so a send can refuse
// a foreign id before it runs any side effects. found is false when no row
// exists; an empty ownerID means the stored task is anonymous.
func (d *DB) A2ATaskOwner(ctx context.Context, taskID string) (ownerID string, found bool, err error) {
	var owner *string
	err = d.Pool.QueryRow(ctx, `SELECT owner_id::text FROM a2a_tasks WHERE task_id=$1`, taskID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if owner != nil {
		ownerID = *owner
	}
	return ownerID, true, nil
}

// GetA2ATask reads one task for its owner. Tasks with no owner (anonymous
// suggest tasks) are readable by the unguessable id alone.
func (d *DB) GetA2ATask(ctx context.Context, taskID, ownerID string) (json.RawMessage, bool, error) {
	var doc json.RawMessage
	err := d.Pool.QueryRow(ctx, `
SELECT doc FROM a2a_tasks WHERE task_id=$1 AND (owner_id IS NULL OR owner_id=NULLIF($2,'')::uuid)`, taskID, ownerID).Scan(&doc)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return doc, true, nil
}
