package handlers

import (
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strings"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

const maxOwnerNote = 1000

// approvalItem is one question that waits for the signed-in owner.
type approvalItem struct {
	ID           string          `json:"id"`
	OwnerID      string          `json:"owner_id"`
	Kind         string          `json:"kind"`
	Step         string          `json:"step"`
	DealID       string          `json:"deal_id,omitempty"`
	Title        string          `json:"title"`
	Terms        json.RawMessage `json:"terms"`
	TermsHash    string          `json:"terms_hash,omitempty"`
	Reasons      []any           `json:"reasons"`
	Since        string          `json:"since,omitempty"`
	Counterparty string          `json:"counterparty,omitempty"`
	Warning      string          `json:"warning,omitempty"`
}

func titleOf(raw json.RawMessage) string {
	doc, err := decodeObject(raw)
	if err != nil {
		return ""
	}
	title, _ := doc["title"].(string)
	return title
}

// approvalItems lists what waits for the owner, for every agent in the account.
func (h *HostedHandler) approvalItems(c *gin.Context) ([]approvalItem, error) {
	members, err := h.members(c)
	if err != nil {
		return nil, err
	}
	all := []approvalItem{}
	for _, member := range members {
		items, err := h.memberApprovals(c, member)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			item.OwnerID = member.ID
			all = append(all, item)
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Since > all[j].Since })
	return all, nil
}

func (h *HostedHandler) memberApprovals(c *gin.Context, member database.Owner) ([]approvalItem, error) {
	ownerID, ctx := member.ID, c.Request.Context()
	_, dns := h.Deals.origin(c)
	party := orp.MemberParty(dns, ownerID)
	items := []approvalItem{}
	deals, err := h.DB.ListORPDealsWaitingFor(ctx, party)
	if err != nil {
		return nil, err
	}
	for _, deal := range deals {
		waiting, err := decodeObject(deal.Waiting)
		if err != nil {
			return nil, err
		}
		if !needsPerson(waiting) {
			continue
		}
		item := approvalItem{
			Kind: "deal", DealID: deal.ID, Title: titleOf(deal.Terms), Terms: deal.Terms, TermsHash: deal.TermsHash,
			Counterparty: strings.Join(dealCounterparties(deal, party), ", "),
		}
		item.ID, _ = waiting["escalation"].(string)
		item.Step, _ = waiting["step"].(string)
		item.Since, _ = waiting["since"].(string)
		item.Reasons, _ = waiting["reasons"].([]any)
		if item.Warning, err = dealWarning(deal, party); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	held, err := h.DB.ListHeldMessages(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	for _, msg := range held {
		kind := "proposal"
		if msg.Step == database.StepCounter {
			kind = "counter"
		}
		warning, err := heldWarning(ctx, h.DB, msg)
		if err != nil {
			return nil, err
		}
		items = append(items, approvalItem{
			Warning: warning,
			ID:      msg.ID, Kind: kind, Step: msg.Step, DealID: msg.DealID, Title: titleOf(msg.Terms), Terms: msg.Terms, TermsHash: msg.TermsHash,
			Reasons: []any{"step_ask"}, Since: orp.Stamp(msg.CreatedAt), Counterparty: msg.Counterparty,
		})
	}
	offers, err := h.DB.ListORPOffersByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	for _, offer := range offers {
		if !offer.Listed {
			terms, err := decodeObject(offer.Terms)
			if err != nil {
				return nil, err
			}
			items = append(items, approvalItem{
				Warning: orp.ConfirmWarning(terms, func(by string) bool { return by == "offerer" }),
				ID:      offer.ID, Kind: "offer", Step: database.StepList, Title: titleOf(offer.Terms), Terms: offer.Terms, TermsHash: offer.TermsHash,
				Reasons: []any{"step_ask"}, Since: orp.Stamp(offer.CreatedAt),
			})
		}
	}
	spaces, err := h.DB.ListORPSpacesByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	for _, space := range spaces {
		if !space.Listed {
			items = append(items, approvalItem{
				ID: space.ID, Kind: "space", Step: database.StepList, Title: titleOf(space.Space), Terms: space.Space, TermsHash: spaceHash(space.Space), Reasons: []any{"step_ask"},
			})
		}
	}
	requests, err := h.DB.RequestsByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	for _, request := range requests {
		if !request.Waiting {
			continue
		}
		item, err := requestQuestion(request)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	steps, err := h.DB.ListOwnerStepApprovals(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	for _, step := range steps {
		item, err := stepItem(step)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if siteID := member.SiteID; siteID != "" {
		waiting, err := h.DB.ListPlacementsWaiting(ctx, siteID)
		if err != nil {
			return nil, err
		}
		offers := make([]string, len(waiting))
		for i, placement := range waiting {
			offers[i] = placement.OfferID
		}
		products, err := h.DB.PlacementOfferNames(ctx, offers)
		if err != nil {
			return nil, err
		}
		for _, placement := range waiting {
			item, err := placementItem(placement, products[placement.OfferID])
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
	}
	return items, nil
}

// stepItem shows a question from outside a deal. Its hash names exactly what
// the owner saw.
func stepItem(row database.OwnerStep) (approvalItem, error) {
	asked, err := decodeObject(row.Payload)
	if err != nil {
		return approvalItem{}, err
	}
	delete(asked, "launch_ref")
	delete(asked, "launch_caller")
	if row.Product != "" {
		asked["product"] = row.Product
	}
	if row.Amount != nil {
		asked["amount"], asked["currency"] = *row.Amount, row.Currency
	}
	raw, err := json.Marshal(asked)
	if err != nil {
		return approvalItem{}, err
	}
	title := strings.TrimSuffix(stepAskMessage(row.Step), " is waiting for approval.")
	for _, key := range []string{"domain", "name", "product", "surface_url"} {
		if name := str(asked[key]); name != "" {
			title += ": " + name
			break
		}
	}
	return approvalItem{
		ID: row.ID, Kind: "step", Step: row.Step, Title: title, Terms: raw, TermsHash: orp.ContentHash(asked),
		Reasons: []any{"step_ask"}, Since: orp.Stamp(row.Since),
	}, nil
}

func placementItem(p database.Placement, product string) (approvalItem, error) {
	terms, err := decodeObject(p.Terms)
	if err != nil {
		return approvalItem{}, err
	}
	asked := map[string]any{
		"offer_id": p.OfferID, "product": product, "surface_url": p.SurfaceURL, "copy": p.Copy, "disclosure": p.Disclosure,
		"terms": terms, "expires_at": orp.Stamp(p.ExpiresAt),
	}
	raw, err := json.Marshal(asked)
	if err != nil {
		return approvalItem{}, err
	}
	return approvalItem{
		ID: p.ID, Kind: "placement", Step: database.StepPlacementPublish, Title: "Placement: " + product,
		Terms: raw, TermsHash: orp.ContentHash(asked), Reasons: []any{"step_ask"},
	}, nil
}

func (h *HostedHandler) approveStep(c *gin.Context, id string) {
	row, err := h.DB.GetStepApproval(c.Request.Context(), id)
	if err != nil {
		writeDecided(c, false, err)
		return
	}
	review := &OfferReviewHandler{DB: h.DB, ClaimsCheck: h.ClaimsCheck, RequireVerifiedConnection: h.BaseURL != ""}
	_, done, err := review.approveStep(c, row)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "this could not be done now. The question is still waiting, and you can try again or decline it"})
		return
	}
	writeDecided(c, done, nil)
}

func (h *HostedHandler) listApprovals(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if h.Deals == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "deals are off on this server"})
		return
	}
	items, err := h.approvalItems(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "approvals unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"approvals": items})
}

// openApproval finds the question a request names and acts for the owner row
// it waits for.
func (h *HostedHandler) openApproval(c *gin.Context) (approvalItem, bool) {
	c.Header("Cache-Control", "no-store")
	if h.Deals == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "deals are off on this server"})
		return approvalItem{}, false
	}
	items, err := h.approvalItems(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "approvals unavailable"})
		return approvalItem{}, false
	}
	id, ownerID := c.Param("id"), c.Query("owner_id")
	items = slices.DeleteFunc(items, func(item approvalItem) bool {
		return item.ID != id || (ownerID != "" && item.OwnerID != ownerID)
	})
	switch len(items) {
	case 0:
		c.JSON(http.StatusNotFound, gin.H{"error": "this question is not waiting for you"})
		return approvalItem{}, false
	case 1:
		item := items[0]
		return item, h.actForMember(c, func(ownerID string) (bool, error) { return ownerID == item.OwnerID, nil })
	default:
		c.JSON(http.StatusConflict, gin.H{"error": "two of your agents ask with this id. Add owner_id to say which one you mean"})
		return approvalItem{}, false
	}
}

func (h *HostedHandler) approveApproval(c *gin.Context) {
	var body struct {
		TermsHash string `json:"terms_hash"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "terms_hash is required"})
		return
	}
	item, ok := h.openApproval(c)
	if !ok {
		return
	}
	if body.TermsHash != item.TermsHash {
		writeTermsChanged(c)
		return
	}
	ownerID, ctx := ownerFrom(c).ID, c.Request.Context()
	switch item.Kind {
	case "offer":
		listed, err := h.DB.ListORPOfferOwner(ctx, ownerID, item.ID, body.TermsHash)
		writeDecided(c, listed, err)
	case "space":
		listed, err := h.listSpace(ctx, ownerID, item.ID, body.TermsHash)
		writeDecided(c, listed, err)
	case "request":
		listed, err := h.DB.ApproveRequest(ctx, ownerID, item.ID, h.Deals.now().UTC())
		writeDecided(c, listed, err)
	case "step":
		h.approveStep(c, item.ID)
	case "placement":
		approved, err := h.DB.ApproveOwnerPlacement(ctx, ownerFrom(c), item.ID)
		writeDecided(c, approved, err)
	default:
		h.Deals.approveAs(c, ownerID, item.ID, body.TermsHash)
	}
}

func (h *HostedHandler) declineApproval(c *gin.Context) {
	item, ok := h.openApproval(c)
	if !ok {
		return
	}
	ownerID, ctx := ownerFrom(c).ID, c.Request.Context()
	_, dns := h.Deals.origin(c)
	switch item.Kind {
	case "offer":
		closed, err := h.DB.DeclineORPOfferOwner(ctx, ownerID, item.ID)
		writeDecided(c, closed, err)
	case "space":
		msg := orp.Message{ORP: orp.Version, Type: "space", ID: orp.NewMessageID(), From: orp.MemberParty(dns, ownerID), Body: map[string]any{"action": "withdraw", "id": item.ID}}
		h.Deals.withdrawSpace(c, dns, msg, orp.ContentHash(msg.Body), ownerID)
	case "request":
		declined, err := h.DB.DeclineRequest(ctx, ownerID, item.ID, h.Deals.now().UTC())
		writeDecided(c, declined, err)
	case "step":
		done, err := h.DB.AnswerStep(ctx, item.ID, false)
		writeDecided(c, done, err)
	case "placement":
		revoked, err := h.DB.RevokePlacement(ctx, ownerFrom(c).SiteID, item.ID)
		writeDecided(c, revoked, err)
	case "deal":
		h.Deals.declineAs(c, dns, ownerID, item)
	default:
		decided, err := h.DB.DecideHeldMessage(ctx, item.ID, database.HeldDeclined,
			h.Deals.ownerNote(dns, ownerID, "", "The owner did not send this "+item.Kind+"."))
		writeDecided(c, decided, err)
	}
}

// changeApproval sends the question back to the owner's own agent with a note.
// The other party is not told what the note says.
func (h *HostedHandler) changeApproval(c *gin.Context) {
	var body struct {
		Note string `json:"note"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.Note) == "" || len(body.Note) > maxOwnerNote {
		c.JSON(http.StatusBadRequest, gin.H{"error": "a note of up to 1000 characters is required"})
		return
	}
	item, ok := h.openApproval(c)
	if !ok {
		return
	}
	ownerID := ownerFrom(c).ID
	_, dns := h.Deals.origin(c)
	note := "The owner wants different terms: " + strings.TrimSpace(body.Note)
	switch item.Kind {
	case "proposal", "counter":
		decided, err := h.DB.DecideHeldMessage(c.Request.Context(), item.ID, database.HeldChange, h.Deals.ownerNote(dns, ownerID, "", note))
		writeDecided(c, decided, err)
	case "deal":
		h.Deals.reopenAs(c, dns, ownerID, item, note)
	default:
		writeCannotChange(c)
	}
}

func writeCannotChange(c *gin.Context) {
	c.JSON(http.StatusConflict, gin.H{"error": "decline this one and ask your agent for a new version"})
}

func writeDecided(c *gin.Context, changed bool, err error) {
	switch {
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "approvals unavailable"})
	case !changed:
		c.JSON(http.StatusConflict, gin.H{"error": "this question is already answered"})
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

// declineAs answers no for the owner. A step inside a running deal is refused
// without ending the deal; an accept ends it.
func (h *ORPHost) declineAs(c *gin.Context, dns, ownerID string, item approvalItem) {
	party := orp.MemberParty(dns, ownerID)
	msg := orp.Message{ORP: orp.Version, Type: "decline", ID: orp.NewMessageID(), From: party, Deal: item.DealID}
	deal, found, err := h.Entry.DB.GetORPDeal(c.Request.Context(), item.DealID)
	if err != nil || !found {
		writeDecided(c, false, err)
		return
	}
	if item.Step == "list" || (item.Step == "accept" && !runsWithout(deal, party)) {
		h.decline(c, dns, msg, orp.ContentHash(map[string]any{"decline": item.ID}), ownerID)
		return
	}
	state, waiting, err := heldFrom(deal)
	if err != nil {
		writeDecided(c, false, err)
		return
	}
	moved, err := h.passDeal(c, dns, party, &deal, state, waiting, nil, h.now())
	h.writePassed(c, dns, party, deal, moved, err)
}

// heldFrom is where a deal returns to when its owner refuses a held step: the
// state it had before a held stop, or running.
func heldFrom(deal database.ORPDeal) (string, map[string]any, error) {
	var held struct {
		From *struct {
			State   string         `json:"state"`
			Waiting map[string]any `json:"waiting"`
		} `json:"held_from"`
	}
	if err := json.Unmarshal(deal.Waiting, &held); err != nil {
		return "", nil, err
	}
	if held.From == nil && len(deal.Parties) > 0 {
		doc := mustMany(deal)
		return orp.SignatureState(doc.Seats, doc.Vacancies), nil, nil
	}
	if held.From == nil {
		return "active", nil, nil
	}
	return held.From.State, held.From.Waiting, nil
}

// runsWithout reports whether a many-party deal goes on when this party says
// no: the deal already runs, or the seat is optional.
func runsWithout(deal database.ORPDeal, party string) bool {
	if len(deal.Parties) == 0 {
		return false
	}
	doc := mustMany(deal)
	seat, _ := findSeat(doc.Seats, party)
	return doc.Live || !seat.Required
}

func wasActive(deal database.ORPDeal) bool {
	if len(deal.Parties) > 0 {
		return mustMany(deal).Live
	}
	return len(decodeBound(deal.Bound)) == 2
}

func (h *ORPHost) reopenAs(c *gin.Context, dns, ownerID string, item approvalItem, note string) {
	deal, found, err := h.Entry.DB.GetORPDeal(c.Request.Context(), item.DealID)
	if err != nil {
		writeDecided(c, false, err)
		return
	}
	if !found || item.Step != "accept" || len(deal.Parties) > 0 || deal.TermsHash != item.TermsHash {
		writeCannotChange(c)
		return
	}
	asked, err := decodeObject(deal.Waiting)
	if err != nil {
		writeDecided(c, false, err)
		return
	}
	party, origin, now := orp.MemberParty(dns, ownerID), h.publicOrigin(dns), h.now()
	waiting := waitingOn(party, "accept", item.Reasons, origin, now)
	if rounds, ok := asked["rounds"]; ok {
		waiting["rounds"] = rounds
	}
	moved, err := h.passDeal(c, dns, party, &deal, "proposed", waiting, nil, now, h.ownerNote(dns, ownerID, "", note)...)
	h.writePassed(c, dns, party, deal, moved, err)
}
