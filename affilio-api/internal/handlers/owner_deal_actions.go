package handlers

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

// proposalWindow is how long a proposal without a date of its own waits.
const proposalWindow = 7 * 24 * time.Hour

var agreedStates = []string{"active", "completed", "disputed"}

// dealPlace is where a mention of the deal goes. The address is for the two
// sides of an agreed deal (LM20).
type dealPlace struct {
	Obligation string `json:"obligation"`
	Title      string `json:"title"`
	Kind       string `json:"kind"`
	URL        string `json:"url,omitempty"`
}

func answerBy(deal database.ORPDeal) *time.Time {
	if deal.ExpiresAt != nil || len(deal.Parties) > 0 {
		return deal.ExpiresAt
	}
	by := deal.UpdatedAt.Add(proposalWindow)
	return &by
}

func waitingOf(deal database.ORPDeal) (map[string]any, error) {
	if len(deal.Waiting) == 0 {
		return nil, nil
	}
	return decodeObject(deal.Waiting)
}

// canAccept reports whether a yes from this party would count now.
func canAccept(deal database.ORPDeal, party string) bool {
	waiting, err := waitingOf(deal)
	if err != nil {
		return false
	}
	asked, step := waiting["party"], waiting["step"]
	if len(deal.Parties) > 0 {
		if asked == party && step != database.StepAccept && step != database.StepList {
			return false
		}
		seat, found := findSeat(mustMany(deal).Seats, party)
		return found && !seat.Signed && slices.Contains([]string{"pending", "awaiting", "active"}, deal.State)
	}
	if deal.ProposalExpired || (deal.State != "proposed" && deal.State != "awaiting") {
		return false
	}
	if asked == nil {
		return deal.State == "proposed" && deal.AcceptorParty == party
	}
	return asked == party && step == database.StepAccept
}

// agreed reports whether a party is bound to the deal, which may start before
// every seat of it has signed.
func agreed(deal database.ORPDeal, party string) bool {
	return slices.Contains(agreedStates, deal.State) && (len(deal.Parties) == 0 || seatSigned(mustMany(deal).Seats, party))
}

// dealPlaces names the places in the terms. The terms may come from the other
// side, so a place that isn't listed stays unnamed until its owner has said yes
// to them.
func (h *HostedHandler) dealPlaces(ctx context.Context, deal database.ORPDeal, viewer string) ([]dealPlace, error) {
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		return nil, err
	}
	approved, err := h.DB.OwnersWhoApproved(ctx, deal.ID, deal.TermsHash)
	if err != nil {
		return nil, err
	}
	var places []dealPlace
	viewerAgreed := agreed(deal, orp.MemberParty(h.host(), viewer))
	obligations, _ := terms["obligations"].([]any)
	for _, item := range obligations {
		obligation, _ := item.(map[string]any)
		named, _ := obligation["space"].(map[string]any)
		obligor, _ := database.ObligationObligor(deal, str(obligation["id"]))
		ownerID := h.Deals.ownerOf(deal, obligor)
		if obligation["action"] != "place" || str(named["id"]) == "" || ownerID == "" {
			continue
		}
		spaces, err := h.DB.AllORPSpacesByOwner(ctx, ownerID)
		if err != nil {
			return nil, err
		}
		space, found := spaceWithID(spaces, str(named["id"]))
		shared := ownerID == viewer || (viewerAgreed && agreed(deal, obligor))
		if !found || !(shared || space.Listed || approved[ownerID] != "") {
			continue
		}
		card, err := cardOf(space)
		if err != nil {
			return nil, err
		}
		place := dealPlace{Obligation: str(obligation["id"]), Title: card.Title, Kind: card.Kind}
		if shared {
			place.URL = card.URL
		}
		places = append(places, place)
	}
	return places, nil
}

// dealOfAccount reads the deal in the path for the owner row that sits on it,
// and answers when there is none.
func (h *HostedHandler) dealOfAccount(c *gin.Context) (database.ORPDeal, bool) {
	deal, found, err := h.DB.GetORPDeal(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return database.ORPDeal{}, false
	}
	asked := c.Query("owner")
	return deal, h.actForMember(c, func(ownerID string) (bool, error) {
		return found && dealHasOwner(deal, ownerID) && (asked == "" || asked == ownerID), nil
	})
}

// acceptOwnerDeal is the owner's own yes to the terms they read (AP26). The
// choices they made for their agents don't bind them.
func (h *HostedHandler) acceptOwnerDeal(c *gin.Context) {
	var body struct {
		TermsHash string `json:"terms_hash"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.TermsHash == "" {
		writeOwnerProblem(c, orp.Invalid("Send the terms_hash of the terms you read.", "/terms_hash"))
		return
	}
	deal, ok := h.dealOfAccount(c)
	if !ok {
		return
	}
	ownerID := ownerFrom(c).ID
	switch {
	case !canAccept(deal, orp.MemberParty(h.host(), ownerID)):
		writeOwnerProblem(c, orp.Problem{Status: http.StatusConflict, Message: "There is nothing for you to answer here now."})
		return
	case body.TermsHash != deal.TermsHash:
		writeOwnerProblem(c, orp.Problem{Status: http.StatusConflict, Message: "The terms changed since you read them. Look at them again.", Field: "/terms_hash"})
		return
	}
	h.answerOwnerDeal(c, func(c *gin.Context) { h.Deals.acceptAsOwner(c, deal, ownerID) })
}

// declineOwnerDeal says no to a proposal, or takes the owner's own one back.
func (h *HostedHandler) declineOwnerDeal(c *gin.Context) {
	deal, ok := h.dealOfAccount(c)
	if !ok {
		return
	}
	h.answerOwnerDeal(c, func(c *gin.Context) {
		h.Deals.sendAsOwner(c, deal, "decline", ownerFrom(c).ID, map[string]any{}, h.Deals.decline)
	})
}

// reportOwnerWork says that the owner did their part. It starts the check and
// proves nothing.
func (h *HostedHandler) reportOwnerWork(c *gin.Context) {
	var body struct {
		Obligation string `json:"obligation"`
		URL        string `json:"url"`
		Note       string `json:"note"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Obligation == "" {
		writeOwnerProblem(c, orp.Invalid("Say which part of the deal is done.", "/obligation"))
		return
	}
	if body.URL != "" && !validSpaceURL(body.URL) {
		writeOwnerProblem(c, orp.Invalid("url is the public https address of the mention.", "/url"))
		return
	}
	if problem, bad := noteProblem(body.Note, "/note"); bad {
		writeOwnerProblem(c, problem)
		return
	}
	deal, ok := h.dealOfAccount(c)
	if !ok {
		return
	}
	message := map[string]any{"obligation": body.Obligation}
	for key, text := range map[string]string{"proof_url": body.URL, "note": body.Note} {
		if text != "" {
			message[key] = text
		}
	}
	h.answerOwnerDeal(c, func(c *gin.Context) {
		h.Deals.sendAsOwner(c, deal, "execute", ownerFrom(c).ID, message, h.Deals.execute)
	})
}

func (h *HostedHandler) answerOwnerDeal(c *gin.Context, act gin.HandlerFunc) {
	if answer := bufferAnswer(c, act); answer.status != http.StatusOK {
		writeRefusal(c, answer)
		return
	}
	h.OwnerDeal(c)
}

// acceptAsOwner stores the yes and, when nobody else has to answer, starts the
// deal in the same call.
func (h *ORPHost) acceptAsOwner(c *gin.Context, deal database.ORPDeal, ownerID string) {
	_, dns := h.origin(c)
	party := orp.MemberParty(dns, ownerID)
	waiting, err := waitingOf(deal)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if waiting["party"] == party && needsPerson(waiting) && (deal.State == "awaiting" || len(deal.Parties) > 0) {
		h.approveAs(c, ownerID, str(waiting["escalation"]), deal.TermsHash)
		return
	}
	if deal.State == "proposed" || len(deal.Parties) > 0 {
		answer := bufferAnswer(c, func(c *gin.Context) {
			h.sendAsOwner(c, deal, "accept", ownerID, map[string]any{"terms_hash": deal.TermsHash}, h.accept)
		})
		if answer.status != http.StatusOK || len(deal.Parties) > 0 {
			c.Data(answer.status, "application/json", answer.body.Bytes())
			return
		}
		if deal, _, err = h.Entry.DB.GetORPDeal(c.Request.Context(), deal.ID); err == nil {
			waiting, err = waitingOf(deal)
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
			return
		}
	}
	if deal.State != "awaiting" || waiting["party"] != party {
		return
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	h.finishOwner03(c, dns, deal, terms, waiting, party)
}

type dealStep func(c *gin.Context, dns string, msg orp.Message, hash, ownerID string)

// sendAsOwner runs one step of a deal as the signed-in owner's own message.
func (h *ORPHost) sendAsOwner(c *gin.Context, deal database.ORPDeal, kind, ownerID string, body map[string]any, step dealStep) {
	_, dns := h.origin(c)
	version := orp.Version
	if len(deal.Parties) > 0 {
		version = orp.Version04
	}
	id, party := orp.NewMessageID(), orp.MemberParty(dns, ownerID)
	envelope, err := decodeObject(rawJSON(map[string]any{
		"orp": version, "type": kind, "id": id, "ts": orp.Stamp(h.now()), "from": party, "deal": deal.ID, "body": body,
	}))
	if err != nil {
		h.writeProblem(c, dns, party, id, internalProblem(), false)
		return
	}
	msg, problem, ok := orp.ParseEnvelope(envelope)
	if !ok {
		h.writeProblem(c, dns, party, id, problem, false)
		return
	}
	if h.MessageLimiter != nil && !h.MessageLimiter.Allow(ownerID) {
		h.writeProblem(c, dns, party, id, rateLimited("You did a lot at once. Try again in a minute."), false)
		return
	}
	c.Set(envelopeKey, envelope)
	c.Set(personSentKey, true)
	step(c, dns, msg, orp.ContentHash(envelope), ownerID)
}

func noteProblem(note, field string) (orp.Problem, bool) {
	if len([]rune(note)) > 1000 || showsContact(note) {
		return orp.Invalid("Write at most 1000 characters, without contact details or web addresses.", field), true
	}
	return orp.Problem{}, false
}

func writeOwnerProblem(c *gin.Context, problem orp.Problem) {
	c.JSON(problem.Status, gin.H{"error": problem.Message, "field": strings.TrimPrefix(problem.Field, "/")})
}

// writeRefusal says why a step was refused, in the words of the owner's pages.
func writeRefusal(c *gin.Context, answer *bufferedWriter) {
	refusal, _ := decodeObject(answer.body.Bytes())
	c.Writer.Header().Del("Content-Type")
	c.JSON(answer.status, gin.H{"error": refusalMessage(refusal), "field": ""})
}
