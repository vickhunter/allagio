package handlers

import (
	"bytes"
	"cmp"
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

const (
	answerPayDue = "P2D"
	answerProof  = "attestation"
)

var staysProblem = orp.Invalid("Say how long it stays up, such as P3M.", "/keep")

// ownerAnswer is an answer to a request as the owner fills it in. Return is
// what the other side shows for them, with a price or instead of one.
type ownerAnswer struct {
	Space     string        `json:"space"`
	OwnerID   string        `json:"owner_id"`
	Place     *answerPlace  `json:"place"`
	List      bool          `json:"list"`
	Price     *requestPrice `json:"price"`
	Return    string        `json:"return"`
	PublishOn string        `json:"publish_on"`
	Keep      string        `json:"keep"`
	Label     string        `json:"label"`
	Message   string        `json:"message"`
}

// answerPlace is a blog or newsletter that the owner hasn't listed.
type answerPlace struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

func (a ownerAnswer) problem(now time.Time) (orp.Problem, bool) {
	day, dayErr := time.Parse(time.DateOnly, a.PublishOn)
	keep, keepOK := orp.ParseISODuration(a.Keep)
	switch {
	case (a.Space == "") == (a.Place == nil):
		return orp.Invalid("Say where it will run: one of your listings, or another place.", "/space"), true
	case a.Price == nil && a.Return == "":
		return orp.Invalid("Give your price, or say what you want in return.", "/price"), true
	case a.Price != nil && (a.Price.AmountMinor < 1 || !requestCurrency.MatchString(a.Price.Currency)):
		return orp.Invalid("The price is an amount above zero and a three-letter currency.", "/price"), true
	case dayErr != nil:
		return orp.Invalid("Give the day it goes out, such as 2027-01-15.", "/publish_on"), true
	case endOfDay(day).Before(now):
		return orp.Invalid("The day it goes out is in the past.", "/publish_on"), true
	case a.Keep != "" && (!keepOK || keep <= 0), a.Place != nil && a.staysUnsaid(a.Place.Kind):
		return staysProblem, true
	case a.Label != "" && (utf8.RuneCountInString(a.Label) < 2 || utf8.RuneCountInString(a.Label) > spaceLabel || showsContact(a.Label)):
		return orp.Invalid("The label is the word readers see next to a paid mention, from 2 to 80 characters.", "/label"), true
	}
	if problem, bad := noteProblem(a.Return, "/return"); bad {
		return problem, true
	}
	return noteProblem(a.Message, "/message")
}

// staysUnsaid tells whether a mention on a public page lacks how long it stays
// there. A newsletter issue goes out once (LM24).
func (a ownerAnswer) staysUnsaid(kind string) bool {
	return a.Keep == "" && strings.HasPrefix(kind, "web.")
}

func endOfDay(day time.Time) time.Time {
	return day.Add(24*time.Hour - time.Second)
}

// terms makes the owner the one who places the mention. The request names no
// link that Allagio could look for, so the other side confirms (LM24).
func (a ownerAnswer) terms(title string, space spaceCard) map[string]any {
	day, _ := time.Parse(time.DateOnly, a.PublishOn)
	due := orp.Stamp(endOfDay(day))
	place := map[string]any{
		"id": "placement", "by": "offerer", "action": "place", "due": due, "proof": []any{answerProof},
		"space": map[string]any{"id": space.ID, "kinds": []any{space.Kind}},
	}
	if a.Keep != "" {
		place["keep"] = a.Keep
	}
	obligations, kind := []any{place}, "swap"
	if a.Price != nil {
		kind = "sponsored"
		obligations = append(obligations, map[string]any{
			"id": "payment", "by": "acceptor", "action": "pay", "per": "deal", "after": "placement", "due": answerPayDue,
			"amount": map[string]any{"amount_minor": a.Price.AmountMinor, "currency": a.Price.Currency},
		})
	}
	if a.Return != "" {
		obligations = append(obligations, map[string]any{
			"id": "return", "by": "acceptor", "action": "place", "due": due, "proof": []any{answerProof},
			"content": map[string]any{"brief": a.Return},
		})
	}
	return map[string]any{
		"title": title, "kind": kind, "obligations": obligations,
		"disclosure": map[string]any{"label": cmp.Or(a.Label, space.Label, defaultLabel)},
	}
}

// answerAsOwner sends the signed-in owner's own proposal to the party that
// asked (LM24, AP26).
func (h *HostedHandler) answerAsOwner(c *gin.Context) {
	sent, ok := ownerSent(c)
	if !ok {
		return
	}
	var answer ownerAnswer
	decoder := json.NewDecoder(bytes.NewReader(rawJSON(sent)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&answer); err != nil {
		writeOwnerProblem(c, orp.Invalid("The answer has a field that is unknown or has the wrong type.", ""))
		return
	}
	if problem, bad := answer.problem(h.Deals.now()); bad {
		writeOwnerProblem(c, problem)
		return
	}
	request, found, err := h.DB.ShownRequest(c.Request.Context(), c.Param("id"), h.Deals.now())
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if !found {
		writeOwnerProblem(c, orp.Problem{Status: http.StatusNotFound, Message: "This request is no longer there."})
		return
	}
	members, err := h.members(c)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if slices.ContainsFunc(members, func(member database.Owner) bool { return member.ID == request.OwnerID }) {
		writeOwnerProblem(c, orp.Problem{Status: http.StatusForbidden, Message: "This is your own request."})
		return
	}
	space, saved, problem, err := h.answerSpace(c, answer)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if problem != nil {
		writeOwnerProblem(c, *problem)
		return
	}
	reply, err := h.sendOwnerAnswer(c, request, answer, space)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	accepted := reply.status == http.StatusOK
	if err := h.settlePlace(c, space, saved, accepted && answer.Place != nil && answer.List); err != nil {
		log.Printf("answer to request %s: place %s: %v", request.ID, space.ID, err)
	}
	if !accepted {
		writeRefusal(c, reply)
		return
	}
	deal, _ := decodeObject(reply.body.Bytes())
	c.Writer.Header().Del("Content-Type")
	c.JSON(http.StatusCreated, gin.H{"deal": gin.H{"id": deal["deal"]}})
}

func (h *HostedHandler) sendOwnerAnswer(c *gin.Context, request database.Request, answer ownerAnswer, space database.ORPSpace) (*bufferedWriter, error) {
	card, err := cardOf(space)
	if err != nil {
		return nil, err
	}
	_, dns := h.Deals.origin(c)
	terms := answer.terms(titleOf(request.Body), card)
	return bufferAnswer(c, func(c *gin.Context) {
		if h.Deals.MessageLimiter != nil && !h.Deals.MessageLimiter.Allow(space.OwnerID) {
			h.Deals.writeProblem(c, dns, "", "", rateLimited("You did a lot at once. Try again in a minute."), false)
			return
		}
		c.Set(personSentKey, true)
		h.Deals.sendAnswer(c, dns, space.OwnerID, request, terms, answer.Message)
	}), nil
}

// answerSpace is the place the answer names. A place that isn't listed is
// saved unlisted, so that the sponsor learns its address after a deal. The
// same place is not saved twice. A listing shows only what the owner sent now,
// not what an agent wrote earlier.
func (h *HostedHandler) answerSpace(c *gin.Context, answer ownerAnswer) (space database.ORPSpace, saved bool, problem *orp.Problem, err error) {
	if answer.Place == nil {
		space, problem, err := h.accountSpace(c, answer.Space, answer.OwnerID)
		if err == nil && problem == nil && space.WithdrawnAt != nil {
			problem = &noSpaceProblem
		}
		if err == nil && problem == nil {
			card, err := cardOf(space)
			if err != nil {
				return space, false, nil, err
			}
			if answer.staysUnsaid(card.Kind) {
				return space, false, &staysProblem, nil
			}
		}
		if problem != nil && problem.Field == "" {
			problem = &orp.Problem{Status: problem.Status, Message: problem.Message, Field: "/space"}
		}
		return space, false, problem, err
	}
	form := spaceForm{Kind: answer.Place.Kind, Title: answer.Place.Title, URL: answer.Place.URL, Label: answer.Label}
	ownerID := ownerFrom(c).ID
	spaces, err := h.DB.AllORPSpacesByOwner(c.Request.Context(), ownerID)
	if err != nil {
		return database.ORPSpace{}, false, nil, err
	}
	place := database.ORPSpace{ID: orp.LocalID(spacePrefix), OwnerID: ownerID}
	for _, space := range spaces {
		card, err := cardOf(space)
		if err != nil {
			return database.ORPSpace{}, false, nil, err
		}
		if !card.samePlace(form) {
			continue
		}
		if space.Listed || (space.WithdrawnAt == nil && !answer.List) {
			return space, false, nil, nil
		}
		place = space
		if !answer.List {
			card.Title, card.Label = form.Title, cmp.Or(form.Label, card.Label)
			form = card.spaceForm
			break
		}
	}
	place, problem, err = h.Deals.saveSpace(c, place, form, false)
	if problem != nil && problem.Field != "" {
		problem = &orp.Problem{Status: problem.Status, Message: problem.Message, Field: "/place" + problem.Field}
	}
	return place, true, problem, err
}

// settlePlace lists the place if the owner chose that, and otherwise takes
// down only what this answer saved.
func (h *HostedHandler) settlePlace(c *gin.Context, space database.ORPSpace, saved, list bool) (err error) {
	switch {
	case list && !space.Listed:
		_, err = h.DB.ListORPSpaceOwner(c.Request.Context(), space.OwnerID, space.ID, space.Space)
	case saved && !list:
		_, err = h.DB.WithdrawORPSpace(c.Request.Context(), space.OwnerID, space.ID, h.Deals.now().UTC())
	}
	return err
}
