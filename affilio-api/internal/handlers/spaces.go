package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

const (
	spacePrefix  = "sp_"
	spaceTitle   = 120
	spaceAddress = 2000
)

// spaceForm is a place for mentions in plain fields, as an owner or an agent
// fills it in.
type spaceForm struct {
	Title     string   `json:"title"`
	Kind      string   `json:"kind"`
	URL       string   `json:"url"`
	Topics    []string `json:"topics,omitempty"`
	Languages []string `json:"languages,omitempty"`
	Audience  string   `json:"audience,omitempty"`
	Welcomes  []string `json:"welcomes,omitempty"`
}

// spaceCard is what the owner's side reads of a space.
type spaceCard struct {
	ID       string   `json:"id"`
	OwnerID  string   `json:"owner_id,omitempty"`
	Status   string   `json:"status"`
	Verified []string `json:"verified,omitempty"`
	spaceForm
}

func (f spaceForm) problem() (orp.Problem, bool) {
	switch {
	case strings.TrimSpace(f.Title) == "" || utf8.RuneCountInString(f.Title) > spaceTitle:
		return orp.Invalid("title is required, with at most 120 characters.", "/title"), true
	case showsContact(f.Title):
		return orp.Invalid("The title is public. Leave contact details and web addresses out of it.", "/title"), true
	case !orp.ValidSpaceKind(f.Kind):
		return orp.Invalid("kind is a kind of place, such as web.article for a blog or newsletter.issue for a newsletter.", "/kind"), true
	case !validSpaceURL(f.URL):
		return orp.Invalid("url is the public https address of the place.", "/url"), true
	case len(f.Topics) > 0 && !orp.ValidCategories(f.Topics):
		return orp.Invalid("topics takes up to 5 lowercase subjects, such as software.ai.", "/topics"), true
	case !orp.ValidLanguages(f.Languages):
		return orp.Invalid("languages takes up to 5 codes, such as it or en-GB.", "/languages"), true
	case f.Audience != "" && !orp.AudienceSize(f.Audience):
		return orp.Invalid("audience is one of <1k, 1k-10k, 10k-100k, 100k-1m and >1m.", "/audience"), true
	case !orp.ValidDealKinds(f.Welcomes):
		return orp.Invalid("welcomes takes kinds of deal, such as sponsored, affiliate or swap.", "/welcomes"), true
	}
	return orp.Problem{}, false
}

func validSpaceURL(raw string) bool {
	address, err := url.Parse(raw)
	return err == nil && len(raw) <= spaceAddress && address.Scheme == "https" && address.User == nil && strings.Contains(address.Hostname(), ".")
}

// onto writes the fields into the protocol's space and keeps what the form
// doesn't show.
func (f spaceForm) onto(space map[string]any, id string) {
	family, _, _ := strings.Cut(f.Kind, ".")
	if space["platform"] == nil || space["kind"] != f.Kind {
		space["platform"] = family
	}
	space["id"], space["title"], space["kind"], space["locator"] = id, f.Title, f.Kind, f.URL
	for key, items := range map[string][]string{"topics": f.Topics, "languages": f.Languages, "accepts": f.Welcomes} {
		delete(space, key)
		if len(items) > 0 {
			space[key] = items
		}
	}
	audience, _ := space["audience"].(map[string]any)
	if f.Audience == "" {
		delete(space, "audience")
	} else if audience["size"] != f.Audience {
		space["audience"] = map[string]any{"size": f.Audience, "source": "self_report"}
	}
}

func cardOf(stored database.ORPSpace) (spaceCard, error) {
	var space struct {
		Title     string   `json:"title"`
		Kind      string   `json:"kind"`
		Locator   string   `json:"locator"`
		Topics    []string `json:"topics"`
		Languages []string `json:"languages"`
		Accepts   []string `json:"accepts"`
		Audience  struct {
			Size string `json:"size"`
		} `json:"audience"`
		Verified []struct {
			Method string `json:"method"`
		} `json:"verified"`
	}
	if err := json.Unmarshal(stored.Space, &space); err != nil {
		return spaceCard{}, err
	}
	card := spaceCard{ID: stored.ID, Status: "waiting", spaceForm: spaceForm{
		Title: space.Title, Kind: space.Kind, URL: space.Locator, Topics: space.Topics, Languages: space.Languages,
		Audience: space.Audience.Size, Welcomes: space.Accepts,
	}}
	if stored.Listed {
		card.Status = "listed"
	}
	for _, check := range space.Verified {
		card.Verified = append(card.Verified, check.Method)
	}
	return card, nil
}

func cardsOf(spaces []database.ORPSpace) ([]spaceCard, error) {
	cards := make([]spaceCard, 0, len(spaces))
	for _, space := range spaces {
		card, err := cardOf(space)
		if err != nil {
			return nil, err
		}
		cards = append(cards, card)
	}
	return cards, nil
}

func spaceWithID(spaces []database.ORPSpace, id string) (database.ORPSpace, bool) {
	at := slices.IndexFunc(spaces, func(space database.ORPSpace) bool { return space.ID == id })
	if at < 0 {
		return database.ORPSpace{}, false
	}
	return spaces[at], true
}

// changedForm reads the fields to change over the ones the space has.
func changedForm(stored database.ORPSpace, change json.RawMessage) (spaceForm, bool, error) {
	card, err := cardOf(stored)
	if err != nil {
		return spaceForm{}, false, err
	}
	form := card.spaceForm
	decoder := json.NewDecoder(bytes.NewReader(change))
	decoder.DisallowUnknownFields()
	return form, decoder.Decode(&form) == nil, nil
}

// saveSpace stores the form over the space and checks who controls its
// address. An id that is new to the owner creates a space.
func (h *ORPHost) saveSpace(c *gin.Context, space database.ORPSpace, form spaceForm, listed bool) (database.ORPSpace, error) {
	_, dns := h.origin(c)
	space.Party, space.Listed = orp.MemberParty(dns, space.OwnerID), listed
	fields := map[string]any{}
	if len(space.Space) > 0 {
		if err := json.Unmarshal(space.Space, &fields); err != nil {
			return space, err
		}
	}
	form.onto(fields, space.ID)
	delete(fields, "verified")
	if verified := h.spaceVerified(c, space.OwnerID, space.Party, fields); len(verified) > 0 {
		fields["verified"] = verified
	}
	space.Space = rawJSON(fields)
	return space, h.Entry.DB.SaveORPSpace(c.Request.Context(), space, h.now().UTC())
}

func (h *ORPHost) mountSpaces(r gin.IRouter) {
	r.GET("/v1/spaces", h.mySpaces)
	r.POST("/v1/spaces", h.createSpace)
	r.GET("/v1/spaces/getting-started", h.writerGettingStarted)
	r.PATCH("/v1/spaces/:id", h.changeSpace)
	r.POST("/v1/spaces/:id/withdraw", h.withdrawMySpace)
}

func (h *ORPHost) mySpaces(c *gin.Context) {
	_, dns := h.origin(c)
	ownerID, ok := h.requestCaller(c, dns, "", nil)
	if !ok {
		return
	}
	spaces, err := h.Entry.DB.ListORPSpacesByOwner(c.Request.Context(), ownerID)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	cards, err := cardsOf(spaces)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	writeORP(c, http.StatusOK, gin.H{"spaces": cards}, false)
}

func (h *ORPHost) createSpace(c *gin.Context) {
	_, dns := h.origin(c)
	var form spaceForm
	ownerID, ok := h.requestCaller(c, dns, "space", &form)
	if !ok {
		return
	}
	spaces, err := h.Entry.DB.ListORPSpacesByOwner(c.Request.Context(), ownerID)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	h.listAgentSpace(c, dns, database.ORPSpace{ID: orp.LocalID(spacePrefix), OwnerID: ownerID}, spaces, form, http.StatusCreated)
}

func (h *ORPHost) changeSpace(c *gin.Context) {
	_, dns := h.origin(c)
	var change json.RawMessage
	ownerID, ok := h.requestCaller(c, dns, "space", &change)
	if !ok {
		return
	}
	spaces, err := h.Entry.DB.ListORPSpacesByOwner(c.Request.Context(), ownerID)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	space, found := spaceWithID(spaces, c.Param("id"))
	if !found {
		h.writeProblem(c, dns, "", "", noSpaceProblem, false)
		return
	}
	form, valid, err := changedForm(space, change)
	switch {
	case err != nil:
		h.writeProblem(c, dns, "", "", internalProblem(), false)
	case !valid:
		h.writeProblem(c, dns, "", "", spaceFieldsProblem, false)
	default:
		h.listAgentSpace(c, dns, space, spaces, form, http.StatusOK)
	}
}

// listAgentSpace saves what an agent sent. It waits for the owner unless the
// step list is auto.
func (h *ORPHost) listAgentSpace(c *gin.Context, dns string, space database.ORPSpace, others []database.ORPSpace, form spaceForm, status int) {
	problem, bad := form.problem()
	if !bad {
		problem, bad = listedTwice(space.ID, form, others)
	}
	if bad {
		h.writeProblem(c, dns, "", "", problem, false)
		return
	}
	mode, err := h.listMode(c, space.OwnerID)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	if mode == database.ModeOff {
		h.writeProblem(c, dns, "", "", stepOff("list", "The owner has turned off this step, so this agent cannot list a space."), false)
		return
	}
	saved, err := h.saveSpace(c, space, form, mode == database.ModeAuto)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	card, err := cardOf(saved)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	reply := gin.H{"space": card}
	if !saved.Listed {
		if reply["waiting"], err = h.waitingForOwner(c, saved.OwnerID, saved.ID); err != nil {
			h.writeProblem(c, dns, "", "", internalProblem(), false)
			return
		}
	}
	writeORP(c, status, reply, false)
}

// waitingForOwner says how to reach the person who decides on a listing.
func (h *ORPHost) waitingForOwner(c *gin.Context, ownerID, id string) (gin.H, error) {
	permissions, err := h.Entry.DB.LoadPermissions(c.Request.Context(), ownerID, "")
	if err != nil {
		return nil, err
	}
	origin, _ := h.origin(c)
	waiting := gin.H{
		"step": database.StepList, "reasons": []string{"step_ask"},
		"url": origin + "/owner/deals?" + url.Values{"ask": {id}, "owner": {ownerID}}.Encode(),
	}
	if !permissions.Claimed {
		waiting["claim_first"] = "Nobody has taken over this agent's account yet. Send your owner the link from invite_owner, or POST /v1/party-claims, before this one."
	}
	return waiting, nil
}

// listedTwice refuses a second listing of one place, such as after a retry.
func listedTwice(id string, form spaceForm, spaces []database.ORPSpace) (orp.Problem, bool) {
	for _, space := range spaces {
		card, err := cardOf(space)
		if err == nil && card.ID != id && card.Kind == form.Kind && strings.TrimRight(card.URL, "/") == strings.TrimRight(form.URL, "/") {
			return orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Field: "/url", Message: "You already have this place as " + card.ID + ". Change that one instead."}, true
		}
	}
	return orp.Problem{}, false
}

func (h *ORPHost) withdrawMySpace(c *gin.Context) {
	_, dns := h.origin(c)
	ownerID, ok := h.requestCaller(c, dns, "space", nil)
	if !ok {
		return
	}
	withdrawn, err := h.Entry.DB.WithdrawORPSpace(c.Request.Context(), ownerID, c.Param("id"), h.now().UTC())
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	if !withdrawn {
		h.writeProblem(c, dns, "", "", noSpaceProblem, false)
		return
	}
	writeORP(c, http.StatusOK, gin.H{"id": c.Param("id"), "status": "withdrawn"}, false)
}

var (
	noSpaceProblem     = orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such listing."}
	spaceFieldsProblem = orp.Invalid("The listing has a field that is unknown or has the wrong type.", "")
)

// writerGettingStarted is the recipe for an owner with a blog or newsletter.
func (h *ORPHost) writerGettingStarted(c *gin.Context) {
	_, dns := h.origin(c)
	ownerID, ok := h.requestCaller(c, dns, "", nil)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	spaces, err := h.Entry.DB.ListORPSpacesByOwner(ctx, ownerID)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	permissions, err := h.Entry.DB.LoadPermissions(ctx, ownerID, "")
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	listed := slices.ContainsFunc(spaces, func(space database.ORPSpace) bool { return space.Listed })
	next := gin.H{
		"tool": "find_partners", "args": gin.H{"text": "the subject you write about"},
		"why": "your place is listed. requests in the reply is what others are looking for: answer one with answer_request. check_deals shows proposals sent to you",
	}
	switch {
	case len(spaces) == 0:
		next = gin.H{
			"tool": "create_space",
			"args": gin.H{"title": "name of the blog or newsletter", "kind": "web.article", "url": "https://your-blog.example", "topics": []string{"software.ai"}, "languages": []string{"en"}, "audience": "1k-10k"},
			"why":  "nothing is listed yet, so nobody who looks for a place can find it. Ask your owner for the details, and never guess the audience",
		}
	case !permissions.Claimed:
		next = gin.H{
			"tool": "invite_owner", "args": gin.H{},
			"why": "a person has to take over this account before a deal can start. Send your owner the claim_url",
		}
	case !listed:
		waiting, err := h.waitingForOwner(c, ownerID, spaces[0].ID)
		if err != nil {
			h.writeProblem(c, dns, "", "", internalProblem(), false)
			return
		}
		next = gin.H{
			"tool": "my_spaces", "args": gin.H{},
			"why": "the listing waits for your owner's yes. Send them " + waiting["url"].(string),
		}
	}
	writeORP(c, http.StatusOK, gin.H{
		"recipe": "create_space → invite_owner → your owner's yes → find_partners → answer_request → execute_obligation",
		"steps": []gin.H{
			{"tool": "create_space", "done": len(spaces) > 0},
			{"tool": "invite_owner", "done": permissions.Claimed},
			{"step": "your owner's yes to the listing", "done": listed},
		},
		"next_step": next,
		"tip":       "call get_started with goal content again after each step to stay on the guided path",
	}, false)
}

func (h *HostedHandler) ownerSpaces(c *gin.Context) {
	members, err := h.members(c)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	out := []spaceCard{}
	for _, member := range members {
		spaces, err := h.DB.ListORPSpacesByOwner(c.Request.Context(), member.ID)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		cards, err := cardsOf(spaces)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		for _, card := range cards {
			card.OwnerID = member.ID
			out = append(out, card)
		}
	}
	c.JSON(http.StatusOK, gin.H{"spaces": out})
}

func (h *HostedHandler) createOwnerSpace(c *gin.Context) {
	h.saveOwnerSpace(c, database.ORPSpace{ID: orp.LocalID(spacePrefix), OwnerID: ownerFrom(c).ID}, http.StatusCreated)
}

func (h *HostedHandler) changeOwnerSpace(c *gin.Context) {
	members, err := h.members(c)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	for _, member := range members {
		spaces, err := h.DB.ListORPSpacesByOwner(c.Request.Context(), member.ID)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		if space, found := spaceWithID(spaces, c.Param("id")); found {
			h.saveOwnerSpace(c, space, http.StatusOK)
			return
		}
	}
	writeOwnerSpaceProblem(c, noSpaceProblem)
}

// saveOwnerSpace lists what the signed-in owner sent. Their click is the yes
// that an agent would have to wait for.
func (h *HostedHandler) saveOwnerSpace(c *gin.Context, space database.ORPSpace, status int) {
	var sent json.RawMessage
	if bindBoundedJSON(c, &sent) != nil {
		writeOwnerSpaceProblem(c, spaceFieldsProblem)
		return
	}
	if len(space.Space) == 0 {
		space.Space = json.RawMessage(`{}`)
	}
	form, valid, err := changedForm(space, sent)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if !valid {
		writeOwnerSpaceProblem(c, spaceFieldsProblem)
		return
	}
	if problem, bad := form.problem(); bad {
		writeOwnerSpaceProblem(c, problem)
		return
	}
	others, err := h.DB.ListORPSpacesByOwner(c.Request.Context(), space.OwnerID)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if problem, bad := listedTwice(space.ID, form, others); bad {
		problem.Message = "You already listed this one. Change that listing instead."
		writeOwnerSpaceProblem(c, problem)
		return
	}
	saved, err := h.Deals.saveSpace(c, space, form, true)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	card, err := cardOf(saved)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	card.OwnerID = saved.OwnerID
	c.JSON(status, gin.H{"space": card})
}

func writeOwnerSpaceProblem(c *gin.Context, problem orp.Problem) {
	c.JSON(problem.Status, gin.H{"error": problem.Message, "field": strings.TrimPrefix(problem.Field, "/")})
}

func (h *HostedHandler) withdrawOwnerSpace(c *gin.Context) {
	h.changeOwned(c, func(ownerID string) (bool, error) {
		return h.DB.WithdrawORPSpace(c.Request.Context(), ownerID, c.Param("id"), h.Deals.now().UTC())
	})
}
