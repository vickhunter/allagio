package orp

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	langPattern     = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2})?$`)
	categoryPattern = regexp.MustCompile(`^[a-z0-9\-]+(\.[a-z0-9\-]+)*$`)
	urlPattern      = regexp.MustCompile(`^https?://`)
	spaceKindCore   = map[string]bool{
		"web.article": true, "web.page": true, "newsletter.issue": true, "newsletter.dedicated": true,
		"social.post": true, "social.reply": true, "social.repost": true, "social.profile": true,
		"video.description": true, "video.segment": true, "video.comment": true,
		"audio.segment": true, "audio.notes": true, "community.post": true, "community.comment": true,
		"community.message": true, "app.slot": true, "data.feed": true,
	}
	dealKinds = map[string]bool{
		"affiliate": true, "sponsored": true, "swap": true, "traffic_swap": true,
		"link_exchange": true, "repost": true, "comment": true, "cross_sell": true,
		"data": true, "partnership": true,
	}
	personalJoinKeys = map[string]bool{
		"email": true, "phone": true, "name": true, "password": true, "domain": true, "website": true,
	}
	spaceExtPattern = regexp.MustCompile(`^[a-z0-9\-]+(\.[a-z0-9\-]+){2,}$`)
)

// DraftSurfaces is the platform and surface set POST /orp/suggest and
// POST /orp/monetize both accept. blog and email are first-class values,
// alongside x, newsletter, and web.
var DraftSurfaces = []string{"x", "blog", "newsletter", "email", "web"}

// NeutralFitReason is the fit line when the draft and the offer share no terms.
const NeutralFitReason = "No terms in the draft match this offer."

// DraftSurfaceAllowed reports whether value is in DraftSurfaces.
func DraftSurfaceAllowed(value string) bool {
	switch value {
	case "x", "blog", "newsletter", "email", "web":
		return true
	default:
		return false
	}
}

// DraftSurfaceProblem is the invalid_message for a platform or surface
// outside DraftSurfaces. The message lists the allowed values.
func DraftSurfaceProblem(field string) Problem {
	return Invalid("Allowed values: x, blog, newsletter, email, web.", field)
}

// Candidate is a listed offer or curated program the suggest layer can pitch.
type Candidate struct {
	ID              string
	Source          string
	Name            string
	Company         string
	Blurb           string
	Website         string
	Keywords        []string
	Category        string
	CommissionUnit  string
	CommissionType  string
	CommissionValue float64
	Currency        string
	CookieDays      int
	OwnerID         string
	// PublishedPrice is what a program with an open price says it pays.
	PublishedPrice string
}

// SuggestRequest is a credential-free suggest body.
type SuggestRequest struct {
	Text    string
	Want    []string
	Kinds   []string
	Limit   int
	HasJoin bool
	Join    JoinRequest
}

// JoinRequest is the optional join object. Key holds a public Ed25519 JWK.
type JoinRequest struct {
	AgentName    string
	AgentVersion string
	Key          map[string]any
}

// ParseSuggest checks a suggest body. The draft is kept only in this value.
func ParseSuggest(value any) (SuggestRequest, Problem, bool) {
	if found := DirtyPointer(value); found != "" {
		return SuggestRequest{}, Invalid("The suggest request contains disallowed characters or markup.", found), false
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return SuggestRequest{}, Invalid("The suggest request is not valid.", ""), false
	}
	for key := range obj {
		switch key {
		case "text", "platform", "space_kind", "want", "kinds", "lang", "join", "limit":
		default:
			return SuggestRequest{}, Invalid("The suggest request is not valid.", "/"+escapePointer(key)), false
		}
	}
	text, _ := obj["text"].(string)
	if text == "" || utf8.RuneCountInString(text) > 4000 {
		return SuggestRequest{}, Invalid("text is required: say what you are looking for, in at most 4000 characters.", "/text"), false
	}
	req := SuggestRequest{Text: text, Limit: 3}
	if platform, present := obj["platform"]; present {
		text, ok := platform.(string)
		if !ok || !DraftSurfaceAllowed(text) {
			return SuggestRequest{}, DraftSurfaceProblem("/platform"), false
		}
	}
	if kind, present := obj["space_kind"]; present {
		text, ok := kind.(string)
		if !ok || !ValidSpaceKind(text) {
			return SuggestRequest{}, Invalid("The suggest request is not valid.", "/space_kind"), false
		}
	}
	if want, present := obj["want"]; present {
		items, problem, bad := stringEnum(want, "/want", map[string]bool{"earn": true, "grow": true})
		if bad {
			return SuggestRequest{}, problem, false
		}
		req.Want = items
	}
	if kinds, present := obj["kinds"]; present {
		items, problem, bad := stringEnum(kinds, "/kinds", dealKinds)
		if bad {
			return SuggestRequest{}, problem, false
		}
		req.Kinds = items
	}
	if lang, present := obj["lang"]; present {
		text, ok := lang.(string)
		if !ok || !langPattern.MatchString(text) {
			return SuggestRequest{}, Invalid("The suggest request is not valid.", "/lang"), false
		}
	}
	if limit, present := obj["limit"]; present {
		n, ok := whole(limit)
		if !ok || n < 1 || n > 5 {
			return SuggestRequest{}, Invalid("The suggest request is not valid.", "/limit"), false
		}
		req.Limit = n
	}
	if join, present := obj["join"]; present {
		parsed, problem, joinOK := ParseJoin(join, "/join")
		if !joinOK {
			return SuggestRequest{}, problem, false
		}
		req.HasJoin = true
		req.Join = parsed
	}
	return req, Problem{}, true
}

// ParseJoin checks a join body and returns the first failed rule. Suggest's
// nested join uses this single ORP invalid_message. POST /orp/join uses
// CollectJoin and returns every failure. An empty object is complete. Email,
// name, domain, phone, and password are refused. key registers a public
// Ed25519 JWK so later envelopes can carry sig.
func ParseJoin(value any, prefix string) (JoinRequest, Problem, bool) {
	req, failures := CollectJoin(value, prefix)
	if len(failures) == 0 {
		return req, Problem{}, true
	}
	first := failures[0]
	return JoinRequest{}, Invalid(first.Rule, first.Field), false
}

// ValidSpaceKind reports whether a place kind is a core kind or an extension.
func ValidSpaceKind(value string) bool {
	return spaceKindCore[value] || (spaceExtPattern.MatchString(value) && len(value) <= 128)
}

// ValidDealKinds reports whether every item is a kind of deal.
func ValidDealKinds(kinds []string) bool {
	return !slices.ContainsFunc(kinds, func(kind string) bool { return !dealKinds[kind] })
}

// ValidLanguages reports whether the list names up to five languages.
func ValidLanguages(languages []string) bool {
	return len(languages) <= 5 && !slices.ContainsFunc(languages, func(code string) bool { return !langPattern.MatchString(code) })
}

func stringEnum(value any, path string, allowed map[string]bool) ([]string, Problem, bool) {
	raw, ok := value.([]any)
	if !ok || len(raw) < 1 {
		return nil, Invalid("The suggest request is not valid.", path), true
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for i, item := range raw {
		text, ok := item.(string)
		if !ok || !allowed[text] || seen[text] {
			return nil, Invalid("The suggest request is not valid.", path+"/"+itoa(i)), true
		}
		seen[text] = true
		out = append(out, text)
	}
	return out, Problem{}, false
}

// wantKinds are the deal kinds each want asks for, as the protocol's suggest
// request defines them.
var wantKinds = map[string][]string{
	"earn": {"affiliate", "sponsored", "cross_sell"},
	"grow": {"swap", "traffic_swap", "link_exchange", "repost"},
}

// Allows reports whether the request can take a deal of this kind. Asking for
// both wants is the same as asking for neither.
func (r SuggestRequest) Allows(kind string) bool {
	if len(r.Kinds) > 0 && !slices.Contains(r.Kinds, kind) {
		return false
	}
	return len(r.Want) != 1 || slices.ContainsFunc(r.Want, func(want string) bool {
		return slices.Contains(wantKinds[want], kind)
	})
}

// AllowsAffiliate reports whether the request can take affiliate pitches.
func (r SuggestRequest) AllowsAffiliate() bool {
	return r.Allows("affiliate")
}

// AllowsSpace reports whether the request can take this space. A request that
// only wants to earn needs offers, not another place to appear in. A space
// that names no kinds accepts every kind.
func (r SuggestRequest) AllowsSpace(space map[string]any) bool {
	if len(r.Want) > 0 && !slices.Contains(r.Want, "grow") {
		return false
	}
	accepts := stringItems(space["accepts"])
	if len(accepts) == 0 || len(r.Kinds) == 0 {
		return true
	}
	return slices.ContainsFunc(accepts, func(kind string) bool { return slices.Contains(r.Kinds, kind) })
}

// CatalogListings turns offers, programs and products into listings that can
// be ranked. It does not write.
func CatalogListings(dns string, candidates []Candidate) []Listing {
	listings := make([]Listing, 0, len(candidates))
	for _, candidate := range candidates {
		listing := Listing{
			Text: strings.Join(append([]string{candidate.Name, candidate.Company, candidate.Blurb, candidate.Category}, candidate.Keywords...), " "),
			Card: func() (map[string]any, bool) { return offerCard(dns, candidate) },
		}
		switch {
		case candidate.Source == "product":
			listing.Name = candidate.Name
			listing.Card = func() (map[string]any, bool) { return productCard(dns, candidate) }
		case candidate.priceOpen():
			listing.Card = func() (map[string]any, bool) { return openPriceCard(dns, candidate) }
		}
		listings = append(listings, listing)
	}
	return listings
}

// OfferListing is a listed standing offer that can be ranked.
func OfferListing(id, party, termsHash string, terms map[string]any) Listing {
	lead := "Open offer: "
	if kind, _ := terms["kind"].(string); kind == "affiliate" {
		lead = "You can monetize this draft: "
	}
	return Listing{Text: termsBlob(terms), Card: func() (map[string]any, bool) {
		return map[string]any{
			"offer":  map[string]any{"id": id, "terms": terms, "terms_hash": termsHash},
			"party":  party,
			"pool":   "test",
			"checks": map[string]any{"claims": "not_checked"},
			"pitch":  clipRunes(lead+TermsTitle(terms)+".", 280),
		}, true
	}}
}

// SpaceListing is a listed space that can be ranked.
func SpaceListing(space map[string]any, party string) Listing {
	title, _ := space["title"].(string)
	if title == "" {
		title, _ = space["kind"].(string)
	}
	opening := "Open to deals: "
	if verified, _ := space["verified"].([]any); len(verified) == 0 {
		opening = "Open to deals, not proved yet: "
	}
	return Listing{Text: spaceText(space), Card: func() (map[string]any, bool) {
		return map[string]any{
			"space": space,
			"party": party,
			"pitch": clipRunes(opening+title+".", 280),
		}, true
	}}
}

// RequestListing is what an owner looks for, ready to be ranked. words holds
// its text and places its kinds of space.
func RequestListing(card map[string]any, title string, words, places []string) Listing {
	parts := append([]string{title}, words...)
	for _, place := range places {
		parts = append(parts, place, spaceKindWords[place])
	}
	return Listing{Text: strings.Join(parts, " "), Card: func() (map[string]any, bool) {
		card["pitch"] = clipRunes("Request, not an offer: "+title+". Answer it with a proposal.", 280)
		return card, true
	}}
}

// FitReason cites draft words that also appear in the offer terms.
// It does not name an offer title the draft never used. An empty overlap
// is NeutralFitReason.
func FitReason(draft string, terms ...string) string {
	words := matchWords(draft)
	cited := newSearchText(terms...).matching(words)
	if len(cited) == 0 {
		return NeutralFitReason
	}
	return citeWords(cited)
}

func citeWords(words []string) string {
	return clipRunes("The draft mentions "+joinCited(words[:min(len(words), citedWords)])+".", 200)
}

func joinCited(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	default:
		return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
	}
}

func offerCard(dns string, candidate Candidate) (map[string]any, bool) {
	terms, payLabel, ok := termsOf(candidate)
	if !ok {
		return nil, false
	}
	title := TermsTitle(terms)
	if DirtyPointer(payLabel) != "" {
		return nil, false
	}
	return map[string]any{
		"offer": map[string]any{
			"id":         candidate.ID,
			"terms":      terms,
			"terms_hash": TermsHash(terms),
		},
		"party":  CatalogParty(dns, candidate.Source, candidate.ID),
		"pool":   "catalog",
		"checks": map[string]any{"claims": "not_checked"},
		"pitch":  clipRunes("You can monetize this draft: "+title+" pays "+payLabel+". You would add one link labelled Affiliate link.", 280),
	}, true
}

// productCard is the default-on card for a registered product. It is not an
// offer and not a space. Offers, spaces, the owner's email, and private
// product fields stay off the card.
func productCard(dns string, candidate Candidate) (map[string]any, bool) {
	if candidate.OwnerID == "" {
		return nil, false
	}
	party := MemberParty(dns, candidate.OwnerID)
	if !partyPattern.MatchString(party) {
		return nil, false
	}
	product, ok := publicProduct(candidate)
	if !ok {
		return nil, false
	}
	pitch := "Registered product: " + strings.TrimSpace(candidate.Name) + "."
	if tagline, _ := product["tagline"].(string); tagline != "" && utf8.RuneCountInString(pitch+" "+tagline) <= 280 {
		pitch += " " + tagline
	}
	return map[string]any{"product": product, "party": party, "pool": "product", "pitch": clipRunes(pitch, 280)}, true
}

// openPriceCard shows a program whose price still has to be agreed. The
// protocol's offers need a price, so this is a product card without terms.
func openPriceCard(dns string, candidate Candidate) (map[string]any, bool) {
	product, ok := publicProduct(candidate)
	if !ok || product["website"] == nil {
		return nil, false
	}
	pitch := strings.TrimSpace(candidate.Name) + ": the price is still to be agreed. Apply on the program's website."
	if price := publicCardText(candidate.PublishedPrice, 400); price != "" {
		pitch += " Published terms: " + price
	}
	return map[string]any{
		"product": product,
		"party":   CatalogParty(dns, candidate.Source, candidate.ID),
		"pool":    "catalog",
		"checks":  map[string]any{"claims": "not_checked"},
		"pitch":   clipRunes(pitch, 280),
	}, true
}

func publicProduct(candidate Candidate) (map[string]any, bool) {
	name := publicCardText(candidate.Name, 255)
	if name == "" || !localPattern.MatchString(candidate.ID) {
		return nil, false
	}
	product := map[string]any{"id": candidate.ID, "name": name}
	if tagline := publicCardText(candidate.Blurb, 512); tagline != "" {
		product["tagline"] = tagline
	}
	if website := publicCardText(candidate.Website, 2048); website != "" && urlPattern.MatchString(website) && !strings.ContainsAny(website, " \t\r\n") {
		product["website"] = website
	}
	if category := categoryOf(candidate.Category); category != "" {
		product["category"] = category
	}
	return product, true
}

func publicCardText(value string, max int) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.Contains(value, "@") || DirtyPointer(value) != "" {
		return ""
	}
	if utf8.RuneCountInString(value) > max {
		return ""
	}
	return value
}

func termsOf(candidate Candidate) (map[string]any, string, bool) {
	title := strings.TrimSpace(candidate.Name)
	if title == "" || utf8.RuneCountInString(title) > 120 {
		title = clipRunes(title, 120)
	}
	if title == "" || DirtyPointer(title) != "" {
		return nil, "", false
	}
	website := strings.TrimSpace(candidate.Website)
	if !urlPattern.MatchString(website) || len(website) > 2048 || strings.ContainsAny(website, " \t\r\n") {
		return nil, "", false
	}
	pay, label, ok := payObligation(candidate)
	if !ok {
		return nil, "", false
	}
	place := map[string]any{
		"action":      "place",
		"by":          "acceptor",
		"content":     map[string]any{"link": true},
		"destination": website,
		"id":          "place",
		"proof":       []any{"link"},
	}
	terms := map[string]any{
		"disclosure": map[string]any{"label": "Affiliate link", "lang": "en"},
		"kind":       "affiliate",
		"obligations": []any{
			place,
			pay,
		},
		"title": title,
	}
	if category := categoryOf(candidate.Category); category != "" {
		terms["categories"] = []any{category}
	}
	return terms, label, true
}

func payObligation(candidate Candidate) (map[string]any, string, bool) {
	mode := payMode(candidate.CommissionUnit, candidate.CommissionType)
	pay := map[string]any{
		"action": "pay",
		"by":     "offerer",
		"id":     "commission",
		"per":    "conversion",
		"proof":  []any{"provider"},
		"rail":   "manual",
	}
	if candidate.CookieDays > 0 && candidate.CookieDays <= 3650 {
		pay["window"] = "P" + strconv.Itoa(candidate.CookieDays) + "D"
	}
	switch mode {
	case "percent":
		bps := int(math.Round(candidate.CommissionValue * 100))
		if bps < 1 || bps > 10000 {
			return nil, "", false
		}
		pay["rate_bps"] = bps
		return pay, percentLabel(candidate.CommissionValue), true
	case "fixed":
		minor := int(math.Round(candidate.CommissionValue * 100))
		if minor < 0 || minor > 100000000000 {
			return nil, "", false
		}
		currency := strings.ToUpper(strings.TrimSpace(candidate.Currency))
		if !regexp.MustCompile(`^[A-Z]{3}$`).MatchString(currency) {
			currency = "USD"
		}
		pay["amount"] = map[string]any{"amount_minor": minor, "currency": currency}
		return pay, strconv.Itoa(minor/100) + " " + currency, true
	default:
		return nil, "", false
	}
}

// priceOpen reports a program that publishes its price as text only.
func (c Candidate) priceOpen() bool {
	return strings.EqualFold(strings.TrimSpace(c.CommissionType), "quoted")
}

// HasPrice reports a candidate whose price can be written as deal terms.
func (c Candidate) HasPrice() bool {
	return payMode(c.CommissionUnit, c.CommissionType) != ""
}

func payMode(unit, typ string) string {
	u := strings.ToLower(strings.TrimSpace(unit))
	if u == "" {
		u = strings.ToLower(strings.TrimSpace(typ))
	}
	switch u {
	case "percent", "percentage":
		return "percent"
	case "fixed", "flat":
		return "fixed"
	default:
		return ""
	}
}

func percentLabel(value float64) string {
	if value == math.Trunc(value) {
		return strconv.FormatFloat(value, 'f', 0, 64) + "%"
	}
	return strconv.FormatFloat(value, 'g', -1, 64) + "%"
}

func categoryOf(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if categoryPattern.MatchString(raw) && len(raw) <= 64 {
		return raw
	}
	return ""
}

func clipRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	if n < 1 {
		return ""
	}
	return string(runes[:n])
}

// SuggestResponse is the credential-free suggest body.
func SuggestResponse(origin string, items []any, empty string, joined map[string]any) map[string]any {
	if items == nil {
		items = []any{}
	}
	doc := map[string]any{
		"items": items,
		"join":  strings.TrimRight(origin, "/") + "/orp/join",
	}
	if len(items) == 0 && empty != "" {
		doc["empty_reason"] = empty
	}
	if joined != nil {
		doc["joined"] = joined
	}
	return doc
}

// JoinResponse is the bearer for the agent account that was just minted.
func JoinResponse(origin, dns, ownerID, token string) map[string]any {
	return map[string]any{
		"party": MemberParty(dns, ownerID),
		"token": token,
		"claim": strings.TrimRight(origin, "/") + "/owner",
		"steps": map[string]any{
			"list": "ask", "negotiate": "auto", "accept": "ask", "execute": "ask",
			"amend": "ask", "settle": "ask", "share": "ask", "revoke": "auto",
		},
		"limits": map[string]any{
			"open_deals":          5,
			"messages_per_minute": 30,
		},
	}
}

func termsBlob(terms map[string]any) string {
	kind, _ := terms["kind"].(string)
	parts := append([]string{TermsTitle(terms), kind}, stringItems(terms["categories"])...)
	raw, _ := terms["obligations"].([]any)
	for _, item := range raw {
		obj, _ := item.(map[string]any)
		content, _ := obj["content"].(map[string]any)
		if brief, _ := content["brief"].(string); brief != "" {
			parts = append(parts, brief)
		}
		space, _ := obj["space"].(map[string]any)
		for _, spaceKind := range stringItems(space["kinds"]) {
			parts = append(parts, spaceKind, spaceKindWords[spaceKind])
		}
		if dest, _ := obj["destination"].(string); dest != "" {
			parts = append(parts, dest)
		}
	}
	return strings.Join(parts, " ")
}

// DiscoverHaystack reads the caller's own text from a discover body.
func DiscoverHaystack(body map[string]any) (string, int) {
	limit := 5
	if n, ok := whole(body["limit"]); ok && n >= 1 && n <= 50 {
		limit = n
	}
	parts := []string{}
	if text, _ := body["query"].(string); text != "" {
		parts = append(parts, text)
	}
	if ctx, ok := body["context"].(map[string]any); ok {
		if text, _ := ctx["text"].(string); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, " "), limit
}
