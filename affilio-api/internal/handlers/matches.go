package handlers

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

const (
	shownMatches = 5
	closeScore   = 80
	nearScore    = 60
)

// matchReason is one fact for or against a match. The owner's page puts it into
// words.
type matchReason struct {
	Code   string        `json:"code"`
	Words  []string      `json:"words,omitempty"`
	Kinds  []string      `json:"kinds,omitempty"`
	Amount *requestPrice `json:"amount,omitempty"`
	Size   string        `json:"size,omitempty"`
}

// matchView is a place or a request that fits. Request and Place hold only what
// anyone may read of them.
type matchView struct {
	ID      string        `json:"id"`
	Level   string        `json:"level"`
	Score   int           `json:"score"`
	Title   string        `json:"title"`
	For     []matchReason `json:"for"`
	Against []matchReason `json:"against"`
	Request *requestBody  `json:"request,omitempty"`
	Place   *placeFacts   `json:"place,omitempty"`
}

type placeFacts struct {
	Party     string   `json:"party"`
	Kind      string   `json:"kind"`
	Topics    []string `json:"topics,omitempty"`
	Languages []string `json:"languages,omitempty"`
	Audience  string   `json:"audience,omitempty"`
}

// matchGroup is what fits one request or one listed place of the account.
type matchGroup struct {
	Kind     string      `json:"kind"`
	ID       string      `json:"id"`
	OwnerID  string      `json:"owner_id"`
	Title    string      `json:"title"`
	LookedAt int         `json:"looked_at"`
	Hidden   int         `json:"hidden"`
	Matches  []matchView `json:"matches"`
}

// theirPlace and theirRequest are what others list, read once for all groups.
// One that can't be read is left out, so it can't spoil everyone's page.
type theirPlace struct {
	id    string
	party string
	card  spaceCard
}

type theirRequest struct {
	id   string
	body requestBody
}

type marketplace struct {
	places           []theirPlace
	placeListings    []orp.Listing
	requests         []theirRequest
	requestListings  []orp.Listing
	hidden           map[database.HiddenMatch]bool
	answered         map[string]bool
	lowestPriceMinor *int64
	currency         string
}

// ownerMatches shows, for every request and listed place of the account, what
// others list that fits, and why (LM25, LM26).
func (h *HostedHandler) ownerMatches(c *gin.Context) {
	groups, err := h.matchGroups(c)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"groups": groups})
}

func (h *HostedHandler) matchGroups(c *gin.Context) ([]matchGroup, error) {
	ctx, now := c.Request.Context(), time.Now()
	members, err := h.members(c)
	if err != nil {
		return nil, err
	}
	market, err := h.readMarketplace(ctx, members, now)
	if err != nil {
		return nil, err
	}
	groups := []matchGroup{}
	for _, member := range members {
		requests, err := h.DB.RequestsByOwner(ctx, member.ID)
		if err != nil {
			return nil, err
		}
		for _, request := range requests {
			if !request.Shown(now) {
				continue
			}
			var body requestBody
			if err := json.Unmarshal(request.Body, &body); err != nil {
				return nil, err
			}
			groups = append(groups, market.placesFor(request, body))
		}
		spaces, err := h.DB.ListORPSpacesByOwner(ctx, member.ID)
		if err != nil {
			return nil, err
		}
		for _, space := range spaces {
			if !space.Listed {
				continue
			}
			card, err := cardOf(space)
			if err != nil {
				return nil, err
			}
			groups = append(groups, market.requestsFor(member.ID, card))
		}
	}
	return groups, nil
}

func (h *HostedHandler) readMarketplace(ctx context.Context, members []database.Owner, now time.Time) (marketplace, error) {
	account := members[0].ID
	m := marketplace{}
	spaces, err := h.DB.ListORPSpaces(ctx, searchPoolSize)
	if err != nil {
		return m, err
	}
	for _, space := range spaces {
		if slices.ContainsFunc(members, func(member database.Owner) bool { return member.ID == space.OwnerID }) {
			continue
		}
		card, err := cardOf(space)
		if err != nil {
			continue
		}
		fields, err := spaceContent(space)
		if err != nil {
			continue
		}
		m.places = append(m.places, theirPlace{id: space.Party + "/" + space.ID, party: space.Party, card: card})
		m.placeListings = append(m.placeListings, orp.SpaceListing(fields, space.Party))
	}
	requests, err := h.DB.ShownRequests(ctx, account, now, searchPoolSize)
	if err != nil {
		return m, err
	}
	for _, request := range requests {
		var body requestBody
		if err := json.Unmarshal(request.Body, &body); err != nil {
			continue
		}
		m.requests = append(m.requests, theirRequest{id: request.ID, body: body})
		m.requestListings = append(m.requestListings, orp.RequestListing(nil, body.Title, append([]string{body.LookingFor}, body.Topics...), body.SpaceKinds))
	}
	if m.hidden, err = h.DB.HiddenMatches(ctx, account); err != nil {
		return m, err
	}
	if m.answered, err = h.DB.AnsweredRequests(ctx, account); err != nil {
		return m, err
	}
	limits, _, err := h.DB.GeneralPermissions(ctx, account)
	m.lowestPriceMinor, m.currency = limits.MinPriceMinor, limits.Currency
	return m, err
}

func (m marketplace) placesFor(request database.Request, body requestBody) matchGroup {
	group := matchGroup{Kind: "request", ID: request.ID, OwnerID: request.OwnerID, Title: body.Title, LookedAt: len(m.places)}
	text := strings.Join(append([]string{body.Title, body.LookingFor}, body.Topics...), " ")
	for _, found := range orp.Matches(text, m.placeListings) {
		place := m.places[found.Index]
		if slices.ContainsFunc(request.Answers, func(answer database.RequestAnswer) bool {
			return answer.Party == place.party && answer.State != "declined" && answer.State != "expired"
		}) {
			continue
		}
		match := matchOf(place.id, place.card.Title, found)
		match.Place = &placeFacts{Party: place.party, Kind: place.card.Kind, Topics: place.card.Topics, Languages: place.card.Languages, Audience: place.card.Audience}
		match.compare(body, place.card)
		if len(place.card.Verified) > 0 {
			match.For = append(match.For, matchReason{Code: "proved"})
		} else {
			match.Against = append(match.Against, matchReason{Code: "not_proved"})
		}
		if place.card.Audience != "" {
			match.For = append(match.For, matchReason{Code: "audience", Size: place.card.Audience})
		} else {
			match.Against = append(match.Against, matchReason{Code: "no_audience"})
		}
		group.add(match, m.hidden)
	}
	return group.closestFirst()
}

func (m marketplace) requestsFor(ownerID string, space spaceCard) matchGroup {
	group := matchGroup{Kind: "space", ID: space.ID, OwnerID: ownerID, Title: space.Title, LookedAt: len(m.requests)}
	text := strings.Join(append([]string{space.Title}, space.Topics...), " ")
	for _, found := range orp.Matches(text, m.requestListings) {
		request := m.requests[found.Index]
		if m.answered[request.id] {
			continue
		}
		match := matchOf(request.id, request.body.Title, found)
		match.Request = &request.body
		match.compare(request.body, space)
		switch price := request.body.Price; {
		case price == nil:
			match.Against = append(match.Against, matchReason{Code: "no_price"})
		case m.lowestPriceMinor != nil && price.Currency == m.currency && price.AmountMinor < *m.lowestPriceMinor:
			match.farOff(matchReason{Code: "below_lowest", Amount: price})
		default:
			match.For = append(match.For, matchReason{Code: "price", Amount: price})
		}
		group.add(match, m.hidden)
	}
	return group.closestFirst()
}

func matchOf(id, title string, found orp.Match) matchView {
	return matchView{ID: id, Title: title, Score: found.Score, For: []matchReason{{Code: "words", Words: found.Words}}, Against: []matchReason{}}
}

// compare adds what a request and a place say about each other, whichever of
// the two is the owner's.
func (v *matchView) compare(request requestBody, place spaceCard) {
	if len(request.SpaceKinds) > 0 {
		if slices.Contains(request.SpaceKinds, place.Kind) {
			v.For = append(v.For, matchReason{Code: "kind", Kinds: []string{place.Kind}})
		} else {
			v.farOff(matchReason{Code: "other_kind", Kinds: request.SpaceKinds})
		}
	}
	if len(place.Topics) > 0 {
		missing := slices.DeleteFunc(slices.Clone(request.Topics), func(topic string) bool { return slices.Contains(place.Topics, topic) })
		if len(missing) > 0 {
			v.Against = append(v.Against, matchReason{Code: "topics", Words: missing})
		}
	}
	if request.Price != nil && len(place.Welcomes) > 0 && !slices.Contains(place.Welcomes, "sponsored") {
		v.farOff(matchReason{Code: "not_welcome"})
	}
}

func (v *matchView) farOff(reason matchReason) {
	v.Against = append(v.Against, reason)
	v.Score = min(v.Score, nearScore-1)
}

func (g *matchGroup) add(match matchView, hidden map[database.HiddenMatch]bool) {
	if hidden[database.HiddenMatch{OwnerID: g.OwnerID, SubjectID: g.ID, MatchID: match.ID}] {
		g.Hidden++
		return
	}
	g.Matches = append(g.Matches, match)
}

func (g matchGroup) closestFirst() matchGroup {
	slices.SortStableFunc(g.Matches, func(a, b matchView) int { return cmp.Compare(b.Score, a.Score) })
	g.Matches = append([]matchView{}, g.Matches[:min(len(g.Matches), shownMatches)]...)
	for i, match := range g.Matches {
		switch {
		case match.Score >= closeScore:
			g.Matches[i].Level = "close"
		case match.Score >= nearScore:
			g.Matches[i].Level = "near"
		default:
			g.Matches[i].Level = "far"
		}
	}
	return g
}

// hideMatch keeps a match out of the owner's list. The other side isn't told.
func (h *HostedHandler) hideMatch(c *gin.Context) {
	var body struct {
		Match string `json:"match"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Match == "" || len(body.Match) > 300 {
		writeOwnerProblem(c, orp.Invalid("Say which match to hide.", "/match"))
		return
	}
	h.changeHidden(c, func(ownerID string) error {
		return h.DB.HideMatch(c.Request.Context(), database.HiddenMatch{OwnerID: ownerID, SubjectID: c.Param("id"), MatchID: body.Match})
	})
}

func (h *HostedHandler) showHiddenMatches(c *gin.Context) {
	h.changeHidden(c, func(ownerID string) error {
		return h.DB.ShowMatches(c.Request.Context(), ownerID, c.Param("id"))
	})
}

// changeHidden acts for the owner row that holds the request or the place in
// the path.
func (h *HostedHandler) changeHidden(c *gin.Context, change func(ownerID string) error) {
	ctx, asked := c.Request.Context(), c.Query("owner")
	if !h.actForMember(c, func(ownerID string) (bool, error) {
		if asked != "" && asked != ownerID {
			return false, nil
		}
		return h.DB.HasRequestOrSpace(ctx, ownerID, c.Param("id"))
	}) {
		return
	}
	if err := change(ownerFrom(c).ID); err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
