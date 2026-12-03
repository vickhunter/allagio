package preview

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	cardSourceSyndication = "syndication"
	cardSourceOG          = "og"
	cardSourceNone        = "none"
	// xCardTimeout caps the syndication read and the og:image fallback
	// together. It stays under the 3s card budget.
	xCardTimeout = 2 * time.Second
)

// XAuthor is the public author of an X post. AvatarURL is the upstream
// https image, before the handler rewrites it to the same-origin proxy.
type XAuthor struct {
	Name      string
	Handle    string
	AvatarURL string
}

// XImage is one public image on an X post. Width and Height are zero when
// the source did not send them.
type XImage struct {
	URL    string
	Width  int
	Height int
}

// XCard is the extra X preview. Source is syndication, og, or none.
// A source failure is Source none with no author and no images.
type XCard struct {
	Author  *XAuthor
	Images  []XImage
	PostURL string
	Source  string
}

func (c XCard) absoluteImage() string {
	for _, image := range c.Images {
		if allowlistedImageURL(image.URL) {
			return image.URL
		}
	}
	return ""
}

func (f Fetcher) readXCard(ctx context.Context, pageURL *url.URL) XCard {
	none := XCard{Source: cardSourceNone}
	id := statusID(pageURL)
	if id == "" {
		return none
	}
	if card, ok := f.cardFromSyndication(ctx, id); ok {
		return card
	}
	if ctx.Err() != nil {
		return none
	}
	if card, ok := f.cardFromOG(ctx, pageURL, id); ok {
		return card
	}
	return none
}

func (f Fetcher) cardFromSyndication(ctx context.Context, id string) (XCard, bool) {
	rawURL := syndicationURL(id)
	if rawURL == "" {
		return XCard{}, false
	}
	status, ctype, body, err := f.getPublic(ctx, rawURL, "application/json")
	if err != nil || status < 200 || status >= 300 || !jsonContent(ctype) || len(body) == 0 {
		return XCard{}, false
	}
	return parseSyndication(id, body)
}

func (f Fetcher) cardFromOG(ctx context.Context, pageURL *url.URL, id string) (XCard, bool) {
	if pageURL == nil {
		return XCard{}, false
	}
	status, ctype, body, err := f.getPublic(ctx, pageURL.String(), "text/html")
	if err != nil || status < 200 || status >= 300 || !htmlContent(ctype) || len(body) == 0 {
		return XCard{}, false
	}
	metas := readMeta(string(body))
	image := pageImageURL(string(body), pageURL.String())
	if !allowlistedImageURL(image) {
		image = ""
	}
	handle := xHandle(strings.TrimPrefix(firstMeta(metas, "twitter:creator"), "@"))
	if image == "" && handle == "" {
		return XCard{}, false
	}
	card := XCard{Source: cardSourceOG}
	if handle != "" {
		card.Author = &XAuthor{Handle: handle}
		card.PostURL = canonicalPostURL(handle, id)
	}
	if image != "" {
		card.Images = []XImage{{URL: image}}
	}
	return card, true
}

func parseSyndication(id string, body []byte) (XCard, bool) {
	var doc struct {
		Type string `json:"__typename"`
		User struct {
			Name   string `json:"name"`
			Screen string `json:"screen_name"`
			Avatar string `json:"profile_image_url_https"`
		} `json:"user"`
		Photos []struct {
			URL    string `json:"url"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
		} `json:"photos"`
		Video struct {
			Poster string `json:"poster"`
		} `json:"video"`
		Media []struct {
			Type   string `json:"type"`
			URL    string `json:"media_url_https"`
			Origin struct {
				Width  int `json:"width"`
				Height int `json:"height"`
			} `json:"original_info"`
		} `json:"mediaDetails"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return XCard{}, false
	}
	if doc.Type != "" && doc.Type != "Tweet" {
		return XCard{}, false
	}
	handle := xHandle(doc.User.Screen)
	if handle == "" {
		return XCard{}, false
	}
	author := &XAuthor{Name: cleanLine(doc.User.Name), Handle: handle}
	if allowlistedImageURL(doc.User.Avatar) {
		author.AvatarURL = doc.User.Avatar
	}
	card := XCard{
		Author:  author,
		PostURL: canonicalPostURL(handle, id),
		Source:  cardSourceSyndication,
	}
	seen := map[string]struct{}{}
	add := func(raw string, width, height int) {
		raw = strings.TrimSpace(raw)
		if !allowlistedImageURL(raw) {
			return
		}
		if _, ok := seen[raw]; ok {
			return
		}
		seen[raw] = struct{}{}
		card.Images = append(card.Images, XImage{URL: raw, Width: width, Height: height})
	}
	for _, photo := range doc.Photos {
		add(photo.URL, photo.Width, photo.Height)
	}
	if len(card.Images) == 0 && doc.Video.Poster != "" {
		width, height := 0, 0
		for _, item := range doc.Media {
			if item.URL == doc.Video.Poster || item.Type == "video" || item.Type == "animated_gif" {
				width, height = item.Origin.Width, item.Origin.Height
				break
			}
		}
		add(doc.Video.Poster, width, height)
	}
	if len(card.Images) == 0 {
		for _, item := range doc.Media {
			if item.Type == "photo" || item.Type == "video" || item.Type == "animated_gif" {
				add(item.URL, item.Origin.Width, item.Origin.Height)
			}
		}
	}
	return card, true
}

func syndicationURL(id string) string {
	if !statusDigits.MatchString(id) {
		return ""
	}
	token := syndicationToken(id)
	if token == "" {
		return ""
	}
	q := url.Values{}
	q.Set("id", id)
	q.Set("token", token)
	return "https://cdn.syndication.twimg.com/tweet-result?" + q.Encode()
}

// syndicationToken is the public embed calculation
// ((Number(id) / 1e15) * Math.PI).toString(36) with zeros and dots removed.
// It is derived from the post id. It is not an API key.
func syndicationToken(id string) string {
	n, err := strconv.ParseFloat(id, 64)
	if err != nil || n <= 0 || math.IsInf(n, 0) || math.IsNaN(n) {
		return ""
	}
	rendered := jsFloatToBase36((n / 1e15) * math.Pi)
	rendered = strings.ReplaceAll(rendered, "0", "")
	return strings.ReplaceAll(rendered, ".", "")
}

// jsFloatToBase36 matches V8 Number.prototype.toString(36) for a positive
// finite double: fraction digits stop at half an ulp, with carry rounding.
func jsFloatToBase36(value float64) string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	if value == 0 {
		return "0"
	}
	nextUp := func(v float64) float64 { return math.Nextafter(v, math.Inf(1)) }
	integer := math.Trunc(value)
	fraction := value - integer
	delta := 0.5 * (nextUp(value) - value)
	if min := nextUp(0); delta < min {
		delta = min
	}
	var fracDigits []byte
	if fraction >= delta {
		for {
			fraction *= 36
			delta *= 36
			digit := int(fraction)
			if digit < 0 {
				digit = 0
			}
			if digit > 35 {
				digit = 35
			}
			fracDigits = append(fracDigits, digits[digit])
			fraction -= float64(digit)
			if (fraction > 0.5 || (fraction == 0.5 && digit%2 == 1)) && fraction+delta > 1 {
				for {
					if len(fracDigits) == 0 {
						integer++
						break
					}
					last := fracDigits[len(fracDigits)-1]
					fracDigits = fracDigits[:len(fracDigits)-1]
					d := int(last - '0')
					if last >= 'a' {
						d = int(last-'a') + 10
					}
					if d+1 < 36 {
						fracDigits = append(fracDigits, digits[d+1])
						break
					}
				}
				break
			}
			if fraction < delta {
				break
			}
		}
	}
	var intDigits []byte
	if integer < 1 {
		intDigits = append(intDigits, '0')
	}
	for integer >= 1 {
		intDigits = append(intDigits, digits[int(math.Mod(integer, 36))])
		integer = math.Trunc(integer / 36)
	}
	for i, j := 0, len(intDigits)-1; i < j; i, j = i+1, j-1 {
		intDigits[i], intDigits[j] = intDigits[j], intDigits[i]
	}
	out := string(intDigits)
	if len(fracDigits) > 0 {
		out += "." + string(fracDigits)
	}
	return out
}

var (
	statusPath   = regexp.MustCompile(`(?i)^/(?:[^/]+/)?status/(\d{1,20})(?:/|$)`)
	statusDigits = regexp.MustCompile(`^[0-9]{1,20}$`)
	xHandlePat   = regexp.MustCompile(`^[A-Za-z0-9_]{1,15}$`)
)

func statusID(pageURL *url.URL) string {
	if pageURL == nil {
		return ""
	}
	match := statusPath.FindStringSubmatch(pageURL.EscapedPath())
	if match == nil {
		return ""
	}
	return match[1]
}

func xHandle(raw string) string {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "@")
	if !xHandlePat.MatchString(raw) {
		return ""
	}
	return raw
}

func canonicalPostURL(handle, id string) string {
	if xHandle(handle) == "" || !statusDigits.MatchString(id) {
		return ""
	}
	return "https://x.com/" + handle + "/status/" + id
}
