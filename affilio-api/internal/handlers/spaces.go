package handlers

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"affilio-api/internal/database"
	"affilio-api/internal/middleware"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

const (
	spacePrefix  = "sp_"
	spaceTitle   = 120
	spaceAddress = 2000
	spaceLabel   = 80
	defaultLabel = "Sponsored"

	// houseRules is a field of Allagio's own. The protocol's space has no place
	// for it, so it stays out of protocol messages.
	houseRules       = "house_rules"
	houseRulesLength = 500
)

// spaceForm is a place for mentions in plain fields, as an owner or an agent
// fills it in.
type spaceForm struct {
	Title     string   `json:"title"`
	Kind      string   `json:"kind"`
	URL       string   `json:"url,omitempty"`
	Topics    []string `json:"topics,omitempty"`
	Languages []string `json:"languages,omitempty"`
	Audience  string   `json:"audience,omitempty"`
	Welcomes  []string `json:"welcomes,omitempty"`
	Label     string   `json:"label,omitempty"`
	Rules     string   `json:"house_rules,omitempty"`
}

// spaceCard is what the owner's side reads of a space. The host looks for
// ProofLine on the page. Version is what the signed-in owner looked at.
type spaceCard struct {
	ID          string     `json:"id"`
	OwnerID     string     `json:"owner_id,omitempty"`
	Status      string     `json:"status"`
	WithdrawnAt *time.Time `json:"withdrawn_at,omitempty"`
	Verified    []string   `json:"verified,omitempty"`
	ProofLine   string     `json:"proof_line,omitempty"`
	Version     string     `json:"version,omitempty"`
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
	case f.URL == "" && strings.HasPrefix(f.Kind, "web."):
		return orp.Invalid("A blog or another web page needs its public https address.", "/url"), true
	case f.URL != "" && !validSpaceURL(f.URL):
		return orp.Invalid("url is the public https address of the place.", "/url"), true
	case len(f.Topics) > 0 && !orp.ValidCategories(f.Topics):
		return orp.Invalid("topics takes up to 5 lowercase subjects, such as software.ai.", "/topics"), true
	case !orp.ValidLanguages(f.Languages) || slices.ContainsFunc(f.Languages, func(code string) bool { return strings.Contains(code, "-") }):
		return orp.Invalid("languages takes up to 5 codes, such as it or en.", "/languages"), true
	case f.Audience != "" && !orp.AudienceSize(f.Audience):
		return orp.Invalid("audience is one of <1k, 1k-10k, 10k-100k, 100k-1m and >1m.", "/audience"), true
	case !orp.ValidDealKinds(f.Welcomes):
		return orp.Invalid("welcomes takes kinds of deal, such as sponsored, affiliate or swap.", "/welcomes"), true
	case f.Label != "" && (utf8.RuneCountInString(f.Label) < 2 || utf8.RuneCountInString(f.Label) > spaceLabel || showsContact(f.Label)):
		return orp.Invalid("label is the word readers see next to a paid mention, from 2 to 80 characters.", "/label"), true
	case utf8.RuneCountInString(f.Rules) > houseRulesLength || showsContact(f.Rules):
		return orp.Invalid("house_rules takes at most 500 characters, without contact details or web addresses.", "/house_rules"), true
	}
	if address, err := url.Parse(f.URL); err == nil && address.Hostname() != "" {
		host := strings.TrimPrefix(strings.ToLower(address.Hostname()), "www.")
		for _, public := range []struct{ field, text string }{{"title", f.Title}, {"label", f.Label}, {houseRules, f.Rules}} {
			if strings.Contains(strings.ToLower(public.text), host) {
				return orp.Invalid("Everyone reads this, and the web address is only for sponsors with a deal. Leave the address out here.", "/"+public.field), true
			}
		}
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
	space["id"], space["title"], space["kind"] = id, f.Title, f.Kind
	for key, text := range map[string]string{"locator": f.URL, houseRules: f.Rules} {
		delete(space, key)
		if text != "" {
			space[key] = text
		}
	}
	label := cmp.Or(f.Label, defaultLabel)
	if disclosure, _ := space["disclosure"].(map[string]any); disclosure["label"] != label {
		space["disclosure"] = map[string]any{"label": label}
	}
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
		Disclosure struct {
			Label string `json:"label"`
		} `json:"disclosure"`
		Rules    string `json:"house_rules"`
		Verified []struct {
			Method string `json:"method"`
		} `json:"verified"`
	}
	if err := json.Unmarshal(stored.Space, &space); err != nil {
		return spaceCard{}, err
	}
	card := spaceCard{ID: stored.ID, Status: "waiting", WithdrawnAt: stored.WithdrawnAt, spaceForm: spaceForm{
		Title: space.Title, Kind: space.Kind, URL: space.Locator, Topics: space.Topics, Languages: space.Languages,
		Audience: space.Audience.Size, Welcomes: space.Accepts, Label: space.Disclosure.Label, Rules: space.Rules,
	}}
	switch {
	case stored.WithdrawnAt != nil:
		card.Status = "withdrawn"
	case stored.Listed:
		card.Status = "listed"
	}
	if space.Locator != "" {
		card.ProofLine = stored.Party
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
func changedForm(stored database.ORPSpace, sent map[string]any) (spaceForm, *orp.Problem, error) {
	for field, value := range sent {
		if value == nil {
			problem := orp.Invalid("Send an empty value to remove a field, not null.", "/"+field)
			return spaceForm{}, &problem, nil
		}
	}
	form := spaceForm{}
	if len(stored.Space) > 0 {
		card, err := cardOf(stored)
		if err != nil {
			return spaceForm{}, nil, err
		}
		form = card.spaceForm
	}
	decoder := json.NewDecoder(bytes.NewReader(rawJSON(sent)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&form); err != nil {
		problem := orp.Invalid("The listing has a field that is unknown or has the wrong type.", "")
		return spaceForm{}, &problem, nil
	}
	return form, nil, nil
}

// saveSpace stores the form over the space that was read. A space without
// content is a new one.
func (h *ORPHost) saveSpace(c *gin.Context, read database.ORPSpace, form spaceForm, listed bool) (database.ORPSpace, *orp.Problem, error) {
	if problem, bad := form.problem(); bad {
		return database.ORPSpace{}, &problem, nil
	}
	fields, err := spaceContent(read)
	if err != nil {
		return database.ORPSpace{}, nil, err
	}
	form.onto(fields, read.ID)
	return h.storeSpace(c, read, fields, listed, func(current []database.ORPSpace) *orp.Problem { return listedTwice(read.ID, form, current) })
}

// lookAgain checks the space's page once more and changes nothing else.
func (h *ORPHost) lookAgain(c *gin.Context, read database.ORPSpace) (database.ORPSpace, *orp.Problem, error) {
	fields, err := spaceContent(read)
	if err != nil {
		return database.ORPSpace{}, nil, err
	}
	return h.storeSpace(c, read, fields, read.Listed, func([]database.ORPSpace) *orp.Problem { return nil })
}

func spaceContent(space database.ORPSpace) (map[string]any, error) {
	fields := map[string]any{}
	if len(space.Space) == 0 {
		return fields, nil
	}
	return fields, json.Unmarshal(space.Space, &fields)
}

// storeSpace checks who controls the address, which can take a while, and
// saves only if the space is still the one that was read.
func (h *ORPHost) storeSpace(c *gin.Context, read database.ORPSpace, fields map[string]any, listed bool, check func([]database.ORPSpace) *orp.Problem) (database.ORPSpace, *orp.Problem, error) {
	_, dns := h.origin(c)
	space := database.ORPSpace{ID: read.ID, OwnerID: read.OwnerID, Party: orp.MemberParty(dns, read.OwnerID), Listed: listed, AgentID: agentID(c)}
	delete(fields, "verified")
	if verified := h.spaceVerified(c, space.OwnerID, space.Party, fields); len(verified) > 0 {
		fields["verified"] = verified
	}
	space.Space = rawJSON(fields)
	var problem *orp.Problem
	err := h.Entry.DB.SaveORPSpace(c.Request.Context(), space, func(current []database.ORPSpace) bool {
		if problem = changedSince(read, current); problem == nil {
			problem = check(current)
		}
		return problem == nil
	}, h.now().UTC())
	if err != nil || problem != nil {
		return database.ORPSpace{}, problem, err
	}
	return space, nil, nil
}

func changedSince(read database.ORPSpace, current []database.ORPSpace) *orp.Problem {
	now, _ := spaceWithID(current, read.ID)
	if bytes.Equal(now.Space, read.Space) && now.Listed == read.Listed && (now.WithdrawnAt == nil) == (read.WithdrawnAt == nil) {
		return nil
	}
	return &spaceChangedProblem
}

func (h *ORPHost) mountSpaces(r gin.IRouter) {
	r.GET("/v1/spaces", h.mySpaces)
	r.POST("/v1/spaces", h.createSpace)
	r.GET("/v1/spaces/getting-started", h.writerGettingStarted)
	r.PATCH("/v1/spaces/:id", h.changeSpace)
	r.POST("/v1/spaces/:id/verify", h.verifyMySpace)
	r.POST("/v1/spaces/:id/withdraw", h.withdrawMySpace)
}

// spaceCaller is the owner behind the call. A connected site, such as a
// WordPress blog, acts for its owner with the site's own key.
func (h *ORPHost) spaceCaller(c *gin.Context, dns, signedType string, into any) (ownerID string, ok bool) {
	if c.GetHeader("X-API-Key") == "" || c.GetHeader("Authorization") != "" {
		return h.requestCaller(c, dns, signedType, into)
	}
	middleware.APIKeyAuth(h.Entry.DB, nil)(c)
	if c.IsAborted() {
		return "", false
	}
	ownerID, err := h.Entry.DB.OwnerIDBySite(c.Request.Context(), c.GetString("site_id"))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		h.writeProblem(c, dns, "", "", orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Message: "Connect this site to an Allagio account first."}, false)
		return "", false
	case err != nil:
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return "", false
	}
	return ownerID, h.callerMayAct(c, dns, ownerID, signedType, into)
}

func (h *ORPHost) mySpaces(c *gin.Context) {
	_, dns := h.origin(c)
	ownerID, ok := h.spaceCaller(c, dns, "", nil)
	if !ok {
		return
	}
	spaces, err := h.Entry.DB.AllORPSpacesByOwner(c.Request.Context(), ownerID)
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
	var sent map[string]any
	ownerID, ok := h.spaceCaller(c, dns, "space", &sent)
	if ok {
		h.listAgentSpace(c, dns, database.ORPSpace{ID: orp.LocalID(spacePrefix), OwnerID: ownerID}, sent, http.StatusCreated)
	}
}

func (h *ORPHost) changeSpace(c *gin.Context) {
	_, dns := h.origin(c)
	var sent map[string]any
	ownerID, ok := h.spaceCaller(c, dns, "space", &sent)
	if !ok {
		return
	}
	spaces, err := h.Entry.DB.AllORPSpacesByOwner(c.Request.Context(), ownerID)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	space, found := spaceWithID(spaces, c.Param("id"))
	if !found {
		h.writeProblem(c, dns, "", "", noSpaceProblem, false)
		return
	}
	h.listAgentSpace(c, dns, space, sent, http.StatusOK)
}

// listAgentSpace saves what an agent sent. It waits for the owner unless the
// step list is auto.
func (h *ORPHost) listAgentSpace(c *gin.Context, dns string, space database.ORPSpace, sent map[string]any, status int) {
	mode, err := h.listMode(c, space.OwnerID)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	if mode == database.ModeOff {
		h.writeProblem(c, dns, "", "", stepOff("list", "The owner has turned off this step, so this agent cannot list a space."), false)
		return
	}
	form, problem, err := changedForm(space, sent)
	if err == nil && problem == nil {
		space, problem, err = h.saveSpace(c, space, form, mode == database.ModeAuto)
	}
	if h.refusedSpace(c, dns, problem, err) {
		return
	}
	card, err := cardOf(space)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	reply := gin.H{"space": card}
	if !space.Listed {
		if reply["waiting"], err = h.waitingForOwner(c, space.OwnerID, space.ID); err != nil {
			h.writeProblem(c, dns, "", "", internalProblem(), false)
			return
		}
	}
	writeORP(c, status, reply, false)
}

func (h *ORPHost) refusedSpace(c *gin.Context, dns string, problem *orp.Problem, err error) bool {
	switch {
	case err != nil:
		h.writeProblem(c, dns, "", "", internalProblem(), false)
	case problem != nil:
		h.writeProblem(c, dns, "", "", *problem, false)
	default:
		return false
	}
	return true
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

func (f spaceForm) samePlace(other spaceForm) bool {
	if f.URL == "" && other.URL == "" {
		return f.Kind == other.Kind && strings.EqualFold(f.Title, other.Title)
	}
	return f.Kind == other.Kind && strings.TrimRight(f.URL, "/") == strings.TrimRight(other.URL, "/")
}

// listedTwice refuses a second listing of one place, such as after a retry.
func listedTwice(id string, form spaceForm, spaces []database.ORPSpace) *orp.Problem {
	for _, space := range spaces {
		card, err := cardOf(space)
		if err == nil && card.ID != id && card.WithdrawnAt == nil && card.samePlace(form) {
			return &orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Field: "/url", Message: "You already listed this place. Change that listing instead."}
		}
	}
	return nil
}

func (h *ORPHost) verifyMySpace(c *gin.Context) {
	_, dns := h.origin(c)
	ownerID, ok := h.spaceCaller(c, dns, "space", nil)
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
	space, problem, err := h.lookAgain(c, space)
	if h.refusedSpace(c, dns, problem, err) {
		return
	}
	card, err := cardOf(space)
	if err != nil {
		h.writeProblem(c, dns, "", "", internalProblem(), false)
		return
	}
	writeORP(c, http.StatusOK, gin.H{"space": card}, false)
}

func (h *ORPHost) withdrawMySpace(c *gin.Context) {
	_, dns := h.origin(c)
	ownerID, ok := h.spaceCaller(c, dns, "space", nil)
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
	noSpaceProblem      = orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such listing."}
	spaceChangedProblem = orp.Problem{Status: http.StatusConflict, Code: "state_conflict", Field: "/version", Message: "This listing changed since you opened it. Look at it again."}
)

// writerGettingStarted is the recipe for an owner with a blog or newsletter.
func (h *ORPHost) writerGettingStarted(c *gin.Context) {
	_, dns := h.origin(c)
	ownerID, ok := h.spaceCaller(c, dns, "", nil)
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
		spaces, err := h.DB.AllORPSpacesByOwner(c.Request.Context(), member.ID)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		for _, space := range spaces {
			card, err := ownerCard(space)
			if err != nil {
				c.Status(http.StatusInternalServerError)
				return
			}
			out = append(out, card)
		}
	}
	c.JSON(http.StatusOK, gin.H{"spaces": out})
}

func ownerCard(space database.ORPSpace) (spaceCard, error) {
	card, err := cardOf(space)
	card.OwnerID, card.Version = space.OwnerID, spaceHash(space.Space)
	return card, err
}

func (h *HostedHandler) createOwnerSpace(c *gin.Context) {
	if sent, ok := ownerSent(c); ok {
		h.saveOwnerSpace(c, database.ORPSpace{ID: orp.LocalID(spacePrefix), OwnerID: ownerFrom(c).ID}, sent, http.StatusCreated)
	}
}

// changeOwnerSpace lists the changed space at once, so the owner names the
// version they looked at: an agent may have changed it since.
func (h *HostedHandler) changeOwnerSpace(c *gin.Context) {
	sent, ok := ownerSent(c)
	if !ok {
		return
	}
	space, ok := h.ownedSpace(c)
	if !ok {
		return
	}
	if sent["version"] != spaceHash(space.Space) {
		writeOwnerProblem(c, spaceChangedProblem)
		return
	}
	delete(sent, "version")
	h.saveOwnerSpace(c, space, sent, http.StatusOK)
}

func ownerSent(c *gin.Context) (map[string]any, bool) {
	raw, problem, ok := readORPBody(c)
	if !ok {
		writeOwnerProblem(c, problem)
		return nil, false
	}
	value, problem, ok := orp.DecodeJSON(raw)
	if !ok {
		writeOwnerProblem(c, problem)
		return nil, false
	}
	sent, ok := value.(map[string]any)
	if !ok {
		writeOwnerProblem(c, orp.Invalid("Send the fields of the listing.", ""))
		return nil, false
	}
	if field := orp.DirtyPointer(value); field != "" {
		writeOwnerProblem(c, orp.Invalid("Write plain text, without HTML or hidden characters.", field))
		return nil, false
	}
	return sent, true
}

// saveOwnerSpace lists what the signed-in owner sent. Their click is the yes
// that an agent would have to wait for.
func (h *HostedHandler) saveOwnerSpace(c *gin.Context, space database.ORPSpace, sent map[string]any, status int) {
	form, problem, err := changedForm(space, sent)
	if err == nil && problem == nil {
		space, problem, err = h.Deals.saveSpace(c, space, form, true)
	}
	writeOwnerSpace(c, space, problem, err, status)
}

func (h *HostedHandler) verifyOwnerSpace(c *gin.Context) {
	space, ok := h.ownedSpace(c)
	if !ok {
		return
	}
	if space.WithdrawnAt != nil {
		writeOwnerProblem(c, noSpaceProblem)
		return
	}
	space, problem, err := h.Deals.lookAgain(c, space)
	writeOwnerSpace(c, space, problem, err, http.StatusOK)
}

func writeOwnerSpace(c *gin.Context, space database.ORPSpace, problem *orp.Problem, err error, status int) {
	if problem != nil {
		writeOwnerProblem(c, *problem)
		return
	}
	var card spaceCard
	if err == nil {
		card, err = ownerCard(space)
	}
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.JSON(status, gin.H{"space": card})
}

// ownedSpace finds the space in the path among those of the account's agents,
// the withdrawn ones included. It answers when there is none.
func (h *HostedHandler) ownedSpace(c *gin.Context) (database.ORPSpace, bool) {
	space, problem, err := h.accountSpace(c, c.Param("id"), c.Query("owner_id"))
	switch {
	case err != nil:
		c.Status(http.StatusInternalServerError)
	case problem != nil:
		writeOwnerProblem(c, *problem)
	}
	return space, err == nil && problem == nil
}

// accountSpace refuses an id that two agents of the account use, unless
// ownerID says which one is meant.
func (h *HostedHandler) accountSpace(c *gin.Context, id, ownerID string) (database.ORPSpace, *orp.Problem, error) {
	members, err := h.members(c)
	if err != nil {
		return database.ORPSpace{}, nil, err
	}
	var found []database.ORPSpace
	for _, member := range members {
		if ownerID != "" && ownerID != member.ID {
			continue
		}
		spaces, err := h.DB.AllORPSpacesByOwner(c.Request.Context(), member.ID)
		if err != nil {
			return database.ORPSpace{}, nil, err
		}
		if space, ok := spaceWithID(spaces, id); ok {
			found = append(found, space)
		}
	}
	switch len(found) {
	case 0:
		return database.ORPSpace{}, &noSpaceProblem, nil
	case 1:
		return found[0], nil, nil
	default:
		return database.ORPSpace{}, &orp.Problem{Status: http.StatusConflict, Message: "Two of your agents have a listing with this id. Add owner_id to say which one you mean.", Field: "/owner_id"}, nil
	}
}

func (h *HostedHandler) withdrawOwnerSpace(c *gin.Context) {
	space, ok := h.ownedSpace(c)
	if !ok {
		return
	}
	withdrawn, err := h.DB.WithdrawORPSpace(c.Request.Context(), space.OwnerID, space.ID, h.Deals.now().UTC())
	switch {
	case err != nil:
		c.Status(http.StatusInternalServerError)
	case !withdrawn:
		writeOwnerProblem(c, noSpaceProblem)
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}
