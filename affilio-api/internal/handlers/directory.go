package handlers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"affilio-api/internal/catalogtax"
	"affilio-api/internal/database"
	"affilio-api/internal/orp"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/currency"
)

const (
	directoryPageSize    = 24
	directoryPageMax     = 100
	directoryNameMax     = 80
	directorySummaryMax  = 200
	directoryWebsiteMax  = 200
	directoryGroupsMax   = 3
	directoryLanguageMax = 5
	directoryWishesMax   = 5
	directoryWishMax     = 80
	directoryOffersShown = 6
)

var languageCode = regexp.MustCompile(`^[a-z]{2,3}$`)

// directoryView is everything an entry and its profile show.
type directoryView struct {
	Kind       string   `json:"kind"`
	Slug       string   `json:"slug"`
	Name       string   `json:"name"`
	Summary    string   `json:"summary"`
	URL        string   `json:"url"`
	Verified   bool     `json:"verified"`
	Categories []string `json:"categories,omitempty"`
	Topics     []string `json:"topics,omitempty"`
	Languages  []string `json:"languages"`
	OpenOffers int      `json:"open_offers"`
	Audience   string   `json:"audience,omitempty"`
	Welcomes   []string `json:"welcomes,omitempty"`
	Refuses    []string `json:"refuses,omitempty"`

	Offers []directoryOffer `json:"offers,omitempty"`
}

type directoryOffer struct {
	Offer string           `json:"offer,omitempty"`
	Title string           `json:"title"`
	Place string           `json:"place,omitempty"`
	Pay   []map[string]any `json:"pay,omitempty"`
	Link  string           `json:"link,omitempty"`
}

type directoryChoice struct {
	Kind   string                 `json:"kind"`
	Listed bool                   `json:"listed"`
	Text   database.DirectoryText `json:"text"`
	Shown  directoryView          `json:"shown"`
}

func viewDirectoryEntry(e database.DirectoryEntry) directoryView {
	view := directoryView{
		Kind: e.Kind, Slug: e.Slug, Name: e.Name, Summary: e.Summary, URL: e.Website, Verified: e.Verified,
		Languages: e.Languages, OpenOffers: e.OpenOffers, Audience: e.Audience, Welcomes: e.Welcomes, Refuses: e.Refuses,
	}
	if e.Kind == database.DirectoryMaker {
		view.Categories = e.Groups
	} else {
		view.Topics = e.Groups
	}
	return view
}

// viewDirectoryProfile also reads the open offers, which only the profile
// shows.
func viewDirectoryProfile(ctx context.Context, db *database.DB, e database.DirectoryEntry) (directoryView, error) {
	view := viewDirectoryEntry(e)
	offers, err := db.DirectoryOffers(ctx, e, directoryOffersShown)
	for _, offer := range offers {
		view.Offers = append(view.Offers, viewDirectoryOffer(offer, e.Kind))
	}
	return view, err
}

func viewDirectoryOffer(offer database.DirectoryOffer, kind string) directoryOffer {
	if offer.Terms == nil {
		return directoryOffer{Title: offer.Title, Pay: []map[string]any{commissionPay(offer)}, Link: "/marketplace/" + offer.ID}
	}
	payer := "offerer"
	if kind == "publisher" {
		payer = "acceptor"
	}
	terms, _ := decodeObject(offer.Terms)
	view := directoryOffer{Offer: offer.ID, Title: orp.TermsTitle(terms)}
	obligations, _ := terms["obligations"].([]any)
	for _, raw := range obligations {
		obligation, _ := raw.(map[string]any)
		switch obligation["action"] {
		case "pay":
			if obligation["by"] != payer {
				continue
			}
			pay := map[string]any{}
			for _, key := range []string{"per", "amount", "rate_bps"} {
				if value, ok := obligation[key]; ok {
					pay[key] = value
				}
			}
			view.Pay = append(view.Pay, pay)
		case "place":
			space, _ := obligation["space"].(map[string]any)
			if kinds, _ := space["kinds"].([]any); len(kinds) > 0 {
				view.Place, _ = kinds[0].(string)
			}
		}
	}
	return view
}

func commissionPay(offer database.DirectoryOffer) map[string]any {
	pay := map[string]any{"per": "conversion"}
	if offer.CommissionType != "flat" {
		pay["rate_bps"] = math.Round(offer.CommissionValue * 100)
		return pay
	}
	if unit, err := currency.ParseISO(offer.Currency); err == nil {
		digits, _ := currency.Standard.Rounding(unit)
		pay["amount"] = map[string]any{"amount_minor": math.Round(offer.CommissionValue * math.Pow10(digits)), "currency": offer.Currency}
	}
	return pay
}

func directoryUnavailable(c *gin.Context, err error) {
	log.Printf("directory unavailable: %v", err)
	c.JSON(http.StatusServiceUnavailable, gin.H{"error": "directory unavailable"})
}

// directoryList is GET /v1/directory/makers and /v1/directory/publishers. It
// shows only accounts whose owner chose to be listed.
func (h *HostedHandler) directoryList(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.DB == nil || h.DB.Pool == nil {
			directoryUnavailable(c, errors.New("no database"))
			return
		}
		query := database.DirectoryQuery{
			Kind: kind, Text: strings.TrimSpace(c.Query("q")), Language: c.Query("lang"), Limit: directoryPageSize,
		}
		query.Group = c.Query("category")
		if kind == database.DirectoryPublisher {
			query.Group = c.Query("topic")
		}
		if limit, err := strconv.Atoi(c.Query("limit")); err == nil && limit > 0 {
			query.Limit = min(limit, directoryPageMax)
		}
		if cursor := c.Query("cursor"); cursor != "" {
			at, slug, ok := readDirectoryCursor(cursor)
			if !ok {
				c.JSON(http.StatusBadRequest, gin.H{"error": "cursor_invalid"})
				return
			}
			query.AfterTime, query.AfterSlug = &at, slug
		}
		size := query.Limit
		query.Limit++
		entries, total, err := h.DB.Directory(c.Request.Context(), query)
		if err != nil {
			directoryUnavailable(c, err)
			return
		}
		var next *string
		if len(entries) > size {
			entries = entries[:size]
			next = directoryCursor(entries[size-1])
		}
		items := make([]directoryView, 0, len(entries))
		for _, entry := range entries {
			items = append(items, viewDirectoryEntry(entry))
		}
		c.JSON(http.StatusOK, gin.H{"items": items, "next_cursor": next, "total": total})
	}
}

func directoryCursor(e database.DirectoryEntry) *string {
	cursor := base64.RawURLEncoding.EncodeToString([]byte(e.ListedAt.UTC().Format(time.RFC3339Nano) + " " + e.Slug))
	return &cursor
}

func readDirectoryCursor(cursor string) (time.Time, string, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, "", false
	}
	stamp, slug, found := strings.Cut(string(raw), " ")
	at, err := time.Parse(time.RFC3339Nano, stamp)
	return at, slug, found && err == nil
}

// directoryEntry is GET /v1/directory/maker/:slug and /publisher/:slug. Every
// name that is not listed gets the same answer.
func (h *HostedHandler) directoryEntry(c *gin.Context) {
	if h.DB == nil || h.DB.Pool == nil {
		directoryUnavailable(c, errors.New("no database"))
		return
	}
	entry, err := h.DB.DirectoryProfile(c.Request.Context(), c.Param("kind"), c.Param("slug"))
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		directoryUnavailable(c, err)
		return
	}
	view, err := viewDirectoryProfile(c.Request.Context(), h.DB, entry)
	if err != nil {
		directoryUnavailable(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

// writeProfile sends the profile page. Its title and description name the
// entry only while it is listed.
func (h *HostedHandler) writeProfile(c *gin.Context) {
	status, view := http.StatusNotFound, h.landingView()
	if h.DB != nil && h.DB.Pool != nil {
		kind := database.DirectoryMaker
		if strings.HasPrefix(c.Request.URL.Path, "/publishers/") {
			kind = database.DirectoryPublisher
		}
		if entry, err := h.DB.DirectoryProfile(c.Request.Context(), kind, c.Param("slug")); err == nil {
			status, view["Listed"] = http.StatusOK, viewDirectoryEntry(entry)
		}
	}
	h.writeBuiltPage(c, status, "profile", view)
}

// publicLine tidies one line that everyone can read, and refuses contact details.
func publicLine(value *string, name string, limit int) error {
	*value = strings.Join(strings.Fields(*value), " ")
	switch {
	case *value == "":
		return errors.New(name + " is required")
	case utf8.RuneCountInString(*value) > limit:
		return errors.New(name + " is too long, the limit is " + strconv.Itoa(limit) + " characters")
	case services.StripDraftPII(*value) != *value:
		return errors.New(name + " cannot have an email address, a phone number or an @name, because everyone can read it")
	}
	return nil
}

func publicWebsite(address string) (string, error) {
	website, err := url.Parse(strings.TrimSpace(address))
	if err != nil || website.Scheme != "https" || !strings.Contains(website.Hostname(), ".") || website.User != nil || len(address) > directoryWebsiteMax {
		return "", errors.New("website is a public https address")
	}
	return website.String(), nil
}

func directoryText(raw []byte, kind string) (database.DirectoryText, error) {
	var text database.DirectoryText
	if json.Unmarshal(raw, &text) != nil {
		return text, errors.New("invalid listing")
	}
	wishes := func(values *[]string, name string) error {
		if len(*values) > directoryWishesMax {
			return errors.New(name + " has five lines at most")
		}
		*values = append([]string{}, *values...)
		for i := range *values {
			if err := publicLine(&(*values)[i], name, directoryWishMax); err != nil {
				return err
			}
		}
		return nil
	}
	if err := errors.Join(
		publicLine(&text.Name, "name", directoryNameMax),
		publicLine(&text.Summary, "summary", directorySummaryMax),
		wishes(&text.Welcomes, "welcomes"),
		wishes(&text.Refuses, "refuses"),
	); err != nil {
		return text, err
	}
	website, err := publicWebsite(text.Website)
	if err != nil {
		return text, err
	}
	text.Website = website
	if len(text.Groups) == 0 || len(text.Groups) > directoryGroupsMax {
		return text, errors.New("groups has one to three categories")
	}
	for _, group := range text.Groups {
		if !catalogtax.Known(group) {
			return text, errors.New("groups uses the categories of the marketplace")
		}
	}
	if len(text.Languages) == 0 || len(text.Languages) > directoryLanguageMax {
		return text, errors.New("languages has one to five codes, such as en")
	}
	for _, language := range text.Languages {
		if !languageCode.MatchString(language) {
			return text, errors.New("languages has one to five codes, such as en")
		}
	}
	if kind == database.DirectoryPublisher {
		if !orp.AudienceSize(text.Audience) {
			return text, errors.New("audience is one of <1k, 1k-10k, 10k-100k, 100k-1m, or >1m")
		}
		return text, nil
	}
	if text.Audience != "" || len(text.Welcomes)+len(text.Refuses) > 0 {
		return text, errors.New("audience, welcomes and refuses are only for a publisher")
	}
	return text, nil
}

func listingKind(c *gin.Context) (string, bool) {
	kind := c.Param("kind")
	if kind != database.DirectoryMaker && kind != database.DirectoryPublisher {
		c.JSON(http.StatusBadRequest, gin.H{"error": "kind is maker or publisher"})
		return "", false
	}
	return kind, true
}

func writeListing(c *gin.Context, db *database.DB, ownerID string) {
	entries, err := db.DirectoryEntries(c.Request.Context(), ownerID)
	if err != nil {
		directoryUnavailable(c, err)
		return
	}
	choices := make([]directoryChoice, 0, len(entries))
	for _, entry := range entries {
		shown, err := viewDirectoryProfile(c.Request.Context(), db, entry)
		if err != nil {
			directoryUnavailable(c, err)
			return
		}
		choices = append(choices, directoryChoice{Kind: entry.Kind, Listed: entry.ListedAt != nil, Text: entry.DirectoryText, Shown: shown})
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"entries": choices})
}

func (h *HostedHandler) ownerListing(c *gin.Context) {
	writeListing(c, h.DB, ownerFrom(c).ID)
}

// putOwnerListing saves the text. With listed true the signed-in owner also
// chooses to show exactly this text to everyone.
func (h *HostedHandler) putOwnerListing(c *gin.Context) {
	kind, ok := listingKind(c)
	if !ok {
		return
	}
	raw, err := readJSONBody(c, 8192)
	var choice struct {
		Listed bool `json:"listed"`
	}
	if err != nil || json.Unmarshal(raw, &choice) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid listing"})
		return
	}
	text, err := directoryText(raw, kind)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	save := h.DB.SaveDirectoryText
	if choice.Listed {
		save = h.DB.ListInDirectory
	}
	ownerID := ownerFrom(c).ID
	if err = save(c.Request.Context(), ownerID, kind, text); err != nil {
		directoryUnavailable(c, err)
		return
	}
	writeListing(c, h.DB, ownerID)
}

func (h *HostedHandler) leaveOwnerListing(c *gin.Context) {
	leaveListing(c, h.DB, ownerFrom(c).ID)
}

func leaveListing(c *gin.Context, db *database.DB, ownerID string) {
	kind, ok := listingKind(c)
	if !ok {
		return
	}
	if err := db.LeaveDirectory(c.Request.Context(), ownerID, kind); err != nil {
		directoryUnavailable(c, err)
		return
	}
	writeListing(c, db, ownerID)
}

func (h *AgentEntry) listingOwner(c *gin.Context) (string, bool) {
	if token, found := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer "); found {
		if grant, err := h.DB.AgentToken(c.Request.Context(), services.HashAPIKey(token), h.mcpResource(c)); err == nil {
			return grant.OwnerID, true
		}
	}
	ownerID, _, ok := h.stepActor(c)
	if ok && c.GetString("offer_scope_id") != "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "key is scoped to one offer"})
		return "", false
	}
	if ok && ownerID == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "owner required"})
		return "", false
	}
	return ownerID, ok
}

// GetListingEntries is GET /v1/listing.
func (h *AgentEntry) GetListingEntries(c *gin.Context) {
	if ownerID, ok := h.listingOwner(c); ok {
		writeListing(c, h.DB, ownerID)
	}
}

// PutListingText is PUT /v1/listing/:kind. An agent writes and changes the
// text. Only the signed-in owner can turn the listing on.
func (h *AgentEntry) PutListingText(c *gin.Context) {
	ownerID, ok := h.listingOwner(c)
	if !ok {
		return
	}
	kind, ok := listingKind(c)
	if !ok {
		return
	}
	raw, err := readJSONBody(c, 8192)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid listing"})
		return
	}
	text, err := directoryText(raw, kind)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err = h.DB.SaveDirectoryText(c.Request.Context(), ownerID, kind, text); err != nil {
		directoryUnavailable(c, err)
		return
	}
	writeListing(c, h.DB, ownerID)
}

// LeaveListing is DELETE /v1/listing/:kind.
func (h *AgentEntry) LeaveListing(c *gin.Context) {
	if ownerID, ok := h.listingOwner(c); ok {
		leaveListing(c, h.DB, ownerID)
	}
}
