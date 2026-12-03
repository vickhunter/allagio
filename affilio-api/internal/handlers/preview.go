package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"affilio-api/internal/database"
	"affilio-api/internal/preview"
	"affilio-api/internal/services"
	"github.com/gin-gonic/gin"
)

const previewBodyLimit = 4096

// PreviewHandler serves POST /api/preview and GET /api/preview/img.
// It reads listed offers and does not write.
type PreviewHandler struct {
	DB           *database.DB
	Limiter      *IPRateLimiter
	ImageLimiter *IPRateLimiter
	Fetch        preview.Fetcher
}

type previewOffer struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Blurb        string `json:"blurb"`
	ListingTrust string `json:"listing_trust"`
	ApplyURL     string `json:"apply_url"`
}

type cardAuthor struct {
	Name      *string `json:"name"`
	Handle    *string `json:"handle"`
	AvatarURL *string `json:"avatar_url"`
}

type cardMedia struct {
	Type   string `json:"type"`
	URL    string `json:"url"`
	Width  *int   `json:"width"`
	Height *int   `json:"height"`
}

func previewBody(page preview.Page, offer *previewOffer) gin.H {
	body := gin.H{
		"channel":   page.Channel,
		"author":    page.Author,
		"text":      page.Text,
		"image_url": page.Image,
		"image":     page.Image,
		"url":       page.URL,
		"demo":      true,
		"title":     page.Title,
		"offer":     offer,
	}
	if page.Channel != "x" {
		return body
	}
	author, media, postURL, source := xCardFields(page.Card)
	body["card_author"] = author
	body["media"] = media
	body["post_url"] = postURL
	body["card_source"] = source
	return body
}

func xCardFields(card preview.XCard) (*cardAuthor, []cardMedia, *string, string) {
	source := card.Source
	if source == "" {
		source = "none"
	}
	media := make([]cardMedia, 0, len(card.Images))
	for _, image := range card.Images {
		proxied := previewProxyPath(image.URL)
		if proxied == "" {
			continue
		}
		item := cardMedia{Type: "image", URL: proxied}
		if image.Width > 0 {
			width := image.Width
			item.Width = &width
		}
		if image.Height > 0 {
			height := image.Height
			item.Height = &height
		}
		media = append(media, item)
	}
	var author *cardAuthor
	if card.Author != nil {
		author = &cardAuthor{}
		if card.Author.Name != "" {
			name := card.Author.Name
			author.Name = &name
		}
		if card.Author.Handle != "" {
			handle := card.Author.Handle
			author.Handle = &handle
		}
		if proxied := previewProxyPath(card.Author.AvatarURL); proxied != "" {
			author.AvatarURL = &proxied
		}
	}
	var postURL *string
	if card.PostURL != "" {
		raw := card.PostURL
		postURL = &raw
	}
	return author, media, postURL, source
}

func previewProxyPath(raw string) string {
	if !preview.AllowlistedImageURL(raw) {
		return ""
	}
	return "/api/preview/img?u=" + url.QueryEscape(raw)
}

func (h *PreviewHandler) Preview(c *gin.Context) {
	ip := strings.TrimSpace(c.ClientIP())
	if ip == "" {
		ip = "unknown"
	}
	if h.Limiter != nil && !h.Limiter.Allow(ip) {
		writePreviewError(c, http.StatusTooManyRequests, "rate_limited", "too many previews", "")
		return
	}
	rawURL, ok := previewURL(c)
	if !ok {
		return
	}
	page, err := h.Fetch.Fetch(c.Request.Context(), rawURL)
	if err != nil {
		writePreviewFetchError(c, page.Channel, err)
		return
	}
	offer, err := h.joinedOffer(c, page)
	if err != nil {
		writePreviewError(c, http.StatusInternalServerError, "preview_failed", "preview failed", "")
		return
	}
	c.JSON(http.StatusOK, previewBody(page, offer))
}

func previewURL(c *gin.Context) (string, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, previewBodyLimit)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		writePreviewError(c, http.StatusBadRequest, "invalid_url", "url must be an http or https link", "")
		return "", false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	var req struct {
		URL string `json:"url"`
	}
	if err = dec.Decode(&req); err != nil {
		writePreviewError(c, http.StatusBadRequest, "invalid_url", "url must be an http or https link", "")
		return "", false
	}
	var extra any
	if err = dec.Decode(&extra); err != io.EOF {
		writePreviewError(c, http.StatusBadRequest, "invalid_url", "url must be an http or https link", "")
		return "", false
	}
	if strings.TrimSpace(req.URL) == "" {
		writePreviewError(c, http.StatusBadRequest, "invalid_url", "url must be an http or https link", "")
		return "", false
	}
	return strings.TrimSpace(req.URL), true
}

func writePreviewFetchError(c *gin.Context, channel string, err error) {
	var unsupported *preview.ChannelError
	switch {
	case errors.As(err, &unsupported):
		writePreviewError(c, http.StatusUnprocessableEntity, "channel_unsupported", "that channel cannot be previewed", unsupported.Channel)
	case errors.Is(err, preview.ErrInvalidURL):
		writePreviewError(c, http.StatusBadRequest, "invalid_url", "url must be an http or https link", "")
	case errors.Is(err, preview.ErrBlocked):
		writePreviewError(c, http.StatusBadRequest, "blocked_url", "that address is not public", "")
	default:
		writePreviewError(c, http.StatusUnprocessableEntity, "unreadable", "that page could not be read", channel)
	}
}

func writePreviewError(c *gin.Context, status int, code, message, channel string) {
	body := gin.H{"code": code, "error": message}
	if channel != "" {
		body["channel"] = channel
	}
	c.JSON(status, body)
}

func (h *PreviewHandler) joinedOffer(c *gin.Context, page preview.Page) (*previewOffer, error) {
	if h.DB == nil || !victorProperty(page.URL) {
		return nil, nil
	}
	offers, err := h.DB.SearchMarketplaceOffers(c.Request.Context(), "00000000-0000-0000-0000-000000000000", "", "joined")
	if err != nil {
		return nil, err
	}
	if len(offers) == 0 {
		return nil, nil
	}
	order := make([]int, len(offers))
	for i := range offers {
		order[i] = i
	}
	terms := make([]services.OfferTerms, len(offers))
	for i, offer := range offers {
		terms[i] = services.OfferTerms{
			Name:     offer.ProductName,
			Tagline:  offer.ProductTagline,
			Category: offer.PrimaryCategory,
			Keywords: offer.Keywords,
			Tags:     offer.Tags,
		}
	}
	if ranked := services.RankPageOffers(page.Text+" "+page.Title, terms); len(ranked) > 0 {
		order = order[:0]
		for _, hit := range ranked {
			order = append(order, hit.Index)
		}
	}
	for _, idx := range order {
		if card := previewOfferCard(offers[idx]); card != nil {
			return card, nil
		}
	}
	return nil, nil
}

func previewOfferCard(offer database.MarketplaceOffer) *previewOffer {
	if offer.ListingTrust != "joined" {
		return nil
	}
	name := cleanPreviewCopy(offer.ProductName)
	blurb := cleanPreviewCopy(offer.ProductTagline)
	if name == "" {
		return nil
	}
	return &previewOffer{
		ID:           offer.OfferID,
		Name:         name,
		Blurb:        blurb,
		ListingTrust: "joined",
		ApplyURL:     publicApplyURL(offer.ApplyURL),
	}
}

func victorProperty(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Hostname() == "" {
		return false
	}
	host := strings.TrimPrefix(strings.ToLower(strings.Trim(parsed.Hostname(), "[]")), "www.")
	if host == "victormotricala.it" {
		return true
	}
	if host == "x.com" || host == "twitter.com" || strings.HasSuffix(host, ".x.com") || strings.HasSuffix(host, ".twitter.com") {
		path := strings.Trim(parsed.EscapedPath(), "/")
		handle, _, _ := strings.Cut(path, "/")
		return strings.EqualFold(handle, "victormotricala")
	}
	return false
}

var previewCopyBanned = regexp.MustCompile(`(?i)\b(?:victor|partners?|official|open[\s-]?source)\b`)

func cleanPreviewCopy(text string) string {
	text = previewCopyBanned.ReplaceAllString(text, " ")
	return strings.Join(strings.Fields(text), " ")
}

func publicApplyURL(raw string) string {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil || !publicHTTPURL(parsed) {
		return ""
	}
	parsed.RawQuery = stripTrackingQuery(parsed.RawQuery)
	if !publicHTTPURL(parsed) {
		return ""
	}
	cleaned := parsed.String()
	again, err := url.Parse(cleaned)
	if err != nil || !publicHTTPURL(again) {
		return ""
	}
	return cleaned
}

func publicHTTPURL(parsed *url.URL) bool {
	if parsed == nil || parsed.Host == "" || parsed.User != nil {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

// stripTrackingQuery drops referral and campaign keys. Other keys stay in
// their original order and encoding. A key is percent-decoded until it stops
// changing, at most five times, so %2572ef is ref. A key that is still
// changing after five decodes, or that fails to decode, is dropped. Values
// are not decoded: nothing matches on them.
func stripTrackingQuery(raw string) string {
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, "&")
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		key := part
		if i := strings.IndexByte(part, '='); i >= 0 {
			key = part[:i]
		}
		decoded, ok := stableQueryUnescape(key)
		if !ok || trackingQueryKey(decoded) {
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, "&")
}

// stableQueryUnescape percent-decodes raw until the result stops changing.
// Five rounds is the cap. A sixth change, or a decoding error, fails closed.
func stableQueryUnescape(raw string) (string, bool) {
	current := raw
	for i := 0; i < 5; i++ {
		next, err := url.QueryUnescape(current)
		if err != nil {
			return "", false
		}
		if next == current {
			return current, true
		}
		current = next
	}
	next, err := url.QueryUnescape(current)
	if err != nil || next != current {
		return "", false
	}
	return current, true
}

func trackingQueryKey(key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	switch key {
	case "ref", "via", "aff", "affiliate", "aff_id", "affid", "partner", "referral", "referrer":
		return true
	default:
		return strings.HasPrefix(key, "utm_")
	}
}

// defaultOfferKeys is the proposed D-161 pairing. The client sends no apply URL.
// Each key is matched to a joined catalog row by product name.
var defaultOfferKeys = []struct {
	Key    string
	Needle string
}{
	{"brevo", "brevo"},
	{"later", "later"},
	{"leadpages", "leadpages"},
	{"instapage", "instapage"},
	{"elevenlabs", "elevenlabs"},
}

func (h *PreviewHandler) DefaultOffers(c *gin.Context) {
	if h.DB == nil {
		c.JSON(http.StatusOK, gin.H{"offers": []any{}})
		return
	}
	offers := make([]gin.H, 0)
	for _, item := range defaultOfferKeys {
		found, err := h.DB.SearchMarketplaceOffers(c.Request.Context(), "00000000-0000-0000-0000-000000000000", item.Needle, "joined")
		if err != nil {
			writePreviewError(c, http.StatusInternalServerError, "preview_failed", "preview failed", "")
			return
		}
		for _, offer := range found {
			if !strings.Contains(strings.ToLower(offer.ProductName), item.Needle) {
				continue
			}
			card := previewOfferCard(offer)
			if card == nil {
				continue
			}
			offers = append(offers, gin.H{
				"key":           item.Key,
				"id":            card.ID,
				"name":          card.Name,
				"blurb":         card.Blurb,
				"listing_trust": card.ListingTrust,
				"apply_url":     card.ApplyURL,
			})
			break
		}
	}
	c.JSON(http.StatusOK, gin.H{"offers": offers})
}
