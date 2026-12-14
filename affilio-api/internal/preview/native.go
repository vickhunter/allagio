package preview

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// VideoCard is the YouTube preview. DurationS is nil when neither oEmbed
// nor the page's og:video:duration states a whole number of seconds.
type VideoCard struct {
	Title        string
	ChannelName  string
	ThumbnailURL string
	Kind         string
	DurationS    *int
}

// ArticleCard is the blog preview from the single page fetch.
// ImageURL is set only when the og:image host is the pasted page's host.
// Published is RFC3339 UTC, or empty when the page has no parseable time.
type ArticleCard struct {
	SiteName  string
	Title     string
	ImageURL  string
	Published string
}

// XMetrics counts are nil when the syndication document does not send them.
// A present zero stays zero. Nothing is filled in from another field.
type XMetrics struct {
	Replies *int
	Reposts *int
	Likes   *int
	Views   *int
}

func verifiedFlag(legacy, blue *bool) *bool {
	if legacy == nil && blue == nil {
		return nil
	}
	on := (legacy != nil && *legacy) || (blue != nil && *blue)
	return &on
}

func intFromRaw(raw json.RawMessage) *int {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil
	}
	if raw[0] == '"' {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return nil
		}
		return nonNegativeInt(text)
	}
	if bytes.Contains(raw, []byte{'.'}) || bytes.Contains(raw, []byte{'e'}) || bytes.Contains(raw, []byte{'E'}) {
		return nil
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil || n < 0 {
		return nil
	}
	return &n
}

func nonNegativeInt(text string) *int {
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsAny(text, ".eE+") {
		return nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 0 {
		return nil
	}
	return &n
}

func viewsCount(raw json.RawMessage) *int {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil
	}
	var obj struct {
		Count json.RawMessage `json:"count"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil
	}
	return intFromRaw(obj.Count)
}

func firstInt(values ...json.RawMessage) *int {
	for _, raw := range values {
		if n := intFromRaw(raw); n != nil {
			return n
		}
	}
	return nil
}

func secondsFromMillis(ms int) *int {
	if ms <= 0 {
		return nil
	}
	s := ms / 1000
	return &s
}

func durationSeconds(raw string) *int {
	return nonNegativeInt(raw)
}

// isoTimestamp returns the source instant in UTC RFC3339.
// A value that is not a timestamp is dropped.
func isoTimestamp(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "Mon Jan 02 15:04:05 -0700 2006"} {
		parsed, err := time.Parse(layout, raw)
		if err != nil {
			continue
		}
		return parsed.UTC().Format(time.RFC3339), true
	}
	return "", false
}

// SameHostImageURL reports an https image whose host is the pasted page's host.
// A different host, a literal address, userinfo, or a non-default port is refused.
func SameHostImageURL(image, page string) bool {
	return sameHostImageURL(image, page)
}

// sameHostImageURL is an https image whose host is the pasted page's host.
func sameHostImageURL(image, page string) bool {
	img, err := parseFetchURL(strings.TrimSpace(image))
	if err != nil || !strings.EqualFold(img.Scheme, "https") || img.User != nil {
		return false
	}
	if port := img.Port(); port != "" && port != "443" {
		return false
	}
	host := canonicalImageHost(img.Hostname())
	if host == "" || ipLiteralHost(host) || localhostImageName(host) {
		return false
	}
	parsedPage, err := parseFetchURL(strings.TrimSpace(page))
	if err != nil || !strings.EqualFold(parsedPage.Scheme, "https") {
		return false
	}
	return host == canonicalImageHost(parsedPage.Hostname())
}
