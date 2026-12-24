// Package a2ui builds the closed set of display-only Allagio surfaces.
package a2ui

import (
	"errors"
	"fmt"
	"math"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	Version                    = "1.0"
	MimeType                   = "application/a2ui+json"
	TemplateOwnerApproval      = "a2ui://allagio/owner-approval/v1"
	TemplateSponsoredPlacement = "a2ui://allagio/sponsored-placement/v1"
	TemplateOfferCard          = "a2ui://allagio/offer-card/v1"
)

type Surface struct {
	Version   string         `json:"version"`
	MimeType  string         `json:"mime_type"`
	Template  string         `json:"template"`
	SurfaceID string         `json:"surface_id"`
	Root      Component      `json:"root"`
	DataModel map[string]any `json:"data_model"`
}

type Component struct {
	Type     string            `json:"type"`
	Props    map[string]string `json:"props,omitempty"`
	Children []Component       `json:"children,omitempty"`
	Action   *Action           `json:"action,omitempty"`
}

type Action struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

func WantsA2UI(r *http.Request) bool {
	switch r.URL.Query().Get("include_a2ui") {
	case "true", "1":
		return true
	}
	for _, header := range r.Header.Values("Accept") {
		for _, item := range strings.Split(header, ",") {
			kind, params, err := mime.ParseMediaType(item)
			if err != nil || kind != MimeType {
				continue
			}
			q, specified := params["q"]
			if !specified {
				return true
			}
			if weight, err := strconv.ParseFloat(q, 64); err == nil && weight > 0 && weight <= 1 {
				return true
			}
		}
	}
	return false
}

// Only scalar display fields are accepted. Never marshal a placement, receipt,
// owner record or payment connection into a component or data model.
var fields = map[string][]string{
	TemplateOwnerApproval:      {"offer_title", "maker_name", "disclosure_label", "placement_copy", "max_liability", "verified_placements_90d", "owner_approval_url", "test_mode_notice"},
	TemplateSponsoredPlacement: {"disclosure_label", "headline", "summary", "cta_label", "tracked_url", "offer_id", "placement_id", "verified_badge"},
	TemplateOfferCard:          {"offer_title", "category", "commission_terms", "budget_audience_fit", "verified_placements_90d", "offer_id"},
}

var unsafeText = regexp.MustCompile(`(?i)<\s*[/!?a-z]|\b(?:javascript|vbscript|data)\s*:|\bon[a-z]+\s*=|\b(?:eval|alert|document\.write)\s*\(`)
var sensitive = regexp.MustCompile(`(?i)[^\s@]+@[^\s@]+\.[^\s@]+|\bbearer\s+|\b(?:(?:sk|rk|pk)_(?:test|live)_|whsec_)` +
	`|\b(?:access_token|token|api[_-]?key|password|secret|client_secret|authorization|csrf)\s*[:=]` +
	`|[a-z0-9_-]{43,}|\b(?:\d[ -]?){13,19}\b|\+\d[\d ().-]{8,}\d|\b\d{3}[ .-]\d{3}[ .-]\d{4}\b`)
var uuid = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)

func safeText(s string) bool {
	return !unsafeText.MatchString(s) && !sensitive.MatchString(uuid.ReplaceAllString(s, ""))
}

func safeURL(raw string) bool {
	if strings.ContainsAny(raw, "\\ \t\r\n") || !safeText(raw) {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || strings.Contains(u.Path, "\\") || strings.HasPrefix(u.Path, "//") {
		return false
	}
	if strings.HasPrefix(raw, "/") {
		return !strings.HasPrefix(raw, "//")
	}
	return (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != ""
}

func ValidateSurface(s Surface) error {
	allowed, ok := fields[s.Template]
	if !ok || s.Version != Version || s.MimeType != MimeType || s.SurfaceID == "" || !safeText(s.SurfaceID) || s.Root.Type != "Card" {
		return errors.New("invalid A2UI envelope")
	}
	for key, value := range s.DataModel {
		if !slices.Contains(allowed, key) {
			return errors.New("unexpected display field")
		}
		switch v := value.(type) {
		case string:
			if key == "verified_placements_90d" || !safeText(v) {
				return errors.New("unsafe display value")
			}
		case int:
			if key != "verified_placements_90d" || v < 0 {
				return errors.New("invalid count")
			}
		case float64: // JSON round-trip
			if key != "verified_placements_90d" || v < 0 || math.IsInf(v, 0) || math.Trunc(v) != v {
				return errors.New("invalid count")
			}
		default:
			return errors.New("invalid display value")
		}
	}
	for _, key := range allowed {
		if _, ok := s.DataModel[key]; !ok && key != "test_mode_notice" && key != "verified_badge" {
			return fmt.Errorf("missing %s", key)
		}
	}
	var target string
	switch s.Template {
	case TemplateOwnerApproval:
		target, _ = s.DataModel["owner_approval_url"].(string)
		u, err := url.Parse(target)
		if err != nil || !safeURL(target) || u.Path != "/owner/placements/"+strings.TrimPrefix(s.SurfaceID, "owner-approval:") || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("invalid owner review URL")
		}
	case TemplateSponsoredPlacement:
		target, _ = s.DataModel["tracked_url"].(string)
		if !safeURL(target) {
			return errors.New("invalid tracked URL")
		}
	}
	badge, err := validateComponent(s.Root, target)
	if err != nil {
		return err
	}
	if s.Template != TemplateOfferCard && (!badge || s.DataModel["disclosure_label"] != "Sponsored") {
		return errors.New("Sponsored badge required")
	}
	return nil
}

func validateComponent(c Component, target string) (bool, error) {
	if c.Type != "Button" && c.Action != nil {
		return false, errors.New("unexpected action")
	}
	switch c.Type {
	case "Card", "Row", "Column", "Divider":
		if len(c.Props) != 0 || (c.Type == "Divider" && len(c.Children) > 0) {
			return false, errors.New("invalid layout")
		}
	case "Text", "Badge", "Button":
		prop := "text"
		if c.Type == "Button" {
			prop = "label"
			if c.Action == nil || c.Action.Type != "open_url" || target == "" || c.Action.URL != target {
				return false, errors.New("invalid button action")
			}
		}
		value, ok := c.Props[prop]
		if !ok || len(c.Props) != 1 || len(c.Children) > 0 || !safeText(value) {
			return false, errors.New("invalid component properties")
		}
		return c.Type == "Badge" && value == "Sponsored", nil
	default:
		return false, errors.New("unsupported component")
	}
	badge := false
	for _, child := range c.Children {
		found, err := validateComponent(child, target)
		if err != nil {
			return false, err
		}
		badge = badge || found
	}
	return badge, nil
}
