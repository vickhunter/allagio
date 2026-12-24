// Package seedcatalog reads Victor's tracked affiliate-program file and plans
// catalog listings. File status "verified" is research status. listing_trust
// verified is only set later, when a maker lists a product on that host.
package seedcatalog

import (
	"encoding/json"
	"io"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"affilio-api/internal/entry"
)

const (
	TrustVerified   = "verified"
	TrustJoined     = "joined"
	TrustUnverified = "unverified"

	ReasonCommissionNotInSource = "commission_not_in_source"
)

// Program is one row of the tracked file. referral_link is present on the
// real file for programs Victor has joined. The sanitized export omits the
// URL and sets has_referral_link instead.
type Program struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Programma       string `json:"programma"`
	Vendor          string `json:"vendor"`
	Category        string `json:"category"`
	Payout          string `json:"payout"`
	PayoutQuote     string `json:"payout_quote"`
	Commission      string `json:"commission"`
	CookieDays      *int   `json:"cookie_days"`
	CookieQuote     string `json:"cookie_quote"`
	Fonte           string `json:"fonte"`
	ApplyURL        string `json:"apply_url"`
	Status          string `json:"status"`
	LastChecked     string `json:"last_checked"`
	ReferralLink    string `json:"referral_link"`
	HasReferralLink bool   `json:"has_referral_link"`
	// BrandDomain is the brand's own host, used to skip an expansion row
	// that repeats a program already in the export.
	BrandDomain string `json:"brand_domain"`
	// Taxonomy is the D-190 slug stored on offers.category. It is not the
	// free-text Category research label.
	Taxonomy string `json:"-"`
	// Why and WhyURL are demand evidence. Expansion rows carry them on the
	// JSONL line. Export rows get them from catalog/export-why.json. They are
	// not listing-card fields.
	Why    string `json:"-"`
	WhyURL string `json:"-"`
}

type catalogFile struct {
	Programs []Program `json:"programs"`
}

// blockReason reports a row that must not be stored. A claims mismatch is
// not a block: the row is stored with the commission text withheld.
func blockReason(p Program) (kind, detail string, blocked bool) {
	if strings.TrimSpace(p.ID) == "" {
		return "skip", "no_id", true
	}
	if Skipped(p.Status) {
		return "skip", strings.ToLower(strings.TrimSpace(p.Status)), true
	}
	if SourceURL(p) == "" {
		return "skip", "no_source_url", true
	}
	if Checked(p) == nil {
		return "skip", "no_last_checked", true
	}
	return "", "", false
}

// Parse reads the programs array. Missing fields are empty.
func Parse(r io.Reader) ([]Program, error) {
	var file catalogFile
	if err := json.NewDecoder(r).Decode(&file); err != nil {
		return nil, err
	}
	if file.Programs == nil {
		return []Program{}, nil
	}
	return file.Programs, nil
}

// ParseFile opens a programs JSON file.
func ParseFile(path string) ([]Program, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(f)
}

// Skipped reports statuses that stay out of the catalog.
func Skipped(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "program_inactive", "waitlist", "candidate":
		return true
	default:
		return false
	}
}

// ListingTrust is joined when the file status is joined and an affiliate
// link is on file: has_referral_link, or a referral_link on the real export.
// The sanitized file has the flag and no URL. Research statuses, including
// "verified", stay unverified. This never returns verified.
func ListingTrust(p Program) string {
	if strings.EqualFold(strings.TrimSpace(p.Status), "joined") && (p.HasReferralLink || strings.TrimSpace(p.ReferralLink) != "") {
		return TrustJoined
	}
	return TrustUnverified
}

var partnerWord = regexp.MustCompile(`(?i)\bpartners?\b`)
var httpURL = regexp.MustCompile(`https?://[^\s]+`)

// PublicCopy removes the word partner or partners from text we compose.
// PartnerStack and partnership stay, because the letters continue. A verbatim
// commission quote is stored as written so the claims check stays intact.
func PublicCopy(s string) string {
	s = partnerWord.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

// DisplayName prefers programma, then name, then the program id.
func DisplayName(p Program) string {
	name := strings.TrimSpace(p.Programma)
	if name == "" {
		name = strings.TrimSpace(p.Name)
	}
	if name == "" {
		name = strings.TrimSpace(p.ID)
	}
	name = PublicCopy(name)
	if name == "" {
		name = strings.TrimSpace(p.ID)
	}
	if len(name) > 255 {
		name = name[:255]
	}
	return name
}

// SourceURL is the first http(s) URL in fonte, otherwise apply_url.
func SourceURL(p Program) string {
	if u := cleanURL(httpURL.FindString(p.Fonte)); u != "" {
		return u
	}
	return cleanURL(strings.TrimSpace(p.ApplyURL))
}

func cleanURL(s string) string {
	s = strings.TrimRight(strings.TrimSpace(s), ".,);")
	parsed, err := url.Parse(s)
	if err != nil || parsed.Host == "" {
		return ""
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return ""
	}
	return s
}

// CatalogHost is the brand host used to skip an expansion row that repeats
// an export program. The public export has no brand_domain field, so the
// host is brand_domain, then fonte, then apply_url. A leading www. is not
// part of the brand, and the host is lowercase.
func CatalogHost(p Program) string {
	raw := strings.TrimSpace(p.BrandDomain)
	if raw == "" {
		raw = SourceURL(p)
	}
	host := WebsiteHost(raw)
	if strings.HasPrefix(host, "www.") {
		host = strings.TrimPrefix(host, "www.")
	}
	return host
}

// WebsiteHost is the lowercase host of a URL or bare domain.
func WebsiteHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}

// sharedPortals are hosts many programs share. A claim has to name the
// program slug as well as the host. Brand-owned domains stay host-only.
var sharedPortals = []string{
	"partnerstack.com",
	"dub.co",
	"dub.sh",
	"impact.com",
	"awin.com",
	"getrewardful.com",
	"firstpromoter.com",
	"tolt.io",
	"tapfiliate.com",
	"shareasale.com",
	"cj.com",
}

var genericSlug = map[string]bool{
	"www": true, "app": true, "ui": true, "dash": true, "market": true,
	"go": true, "link": true, "track": true, "signup": true, "apply": true,
	"application": true, "applicants": true, "new": true, "page": true,
	"partner": true, "partners": true, "affiliate": true, "affiliates": true,
	"campaign-promo-signup": true, "merchant-profile": true,
}

func portalDomain(host string) string {
	host = strings.ToLower(host)
	for _, domain := range sharedPortals {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return domain
		}
	}
	return ""
}

// programSlug is the program on a shared portal: the subdomain when it names
// the program, otherwise the first specific path segment, otherwise the
// company query. An empty slug means the URL is only the portal host.
func programSlug(raw string) string {
	host := WebsiteHost(raw)
	domain := portalDomain(host)
	if domain == "" {
		return ""
	}
	if host != domain {
		labels := strings.Split(strings.TrimSuffix(host, "."+domain), ".")
		for i := len(labels) - 1; i >= 0; i-- {
			label := labels[i]
			if label != "" && !genericSlug[label] {
				return label
			}
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if parsed.Host == "" && !strings.Contains(raw, "://") {
		parsed, err = url.Parse("https://" + raw)
		if err != nil {
			return ""
		}
	}
	for _, seg := range strings.Split(parsed.EscapedPath(), "/") {
		seg = strings.ToLower(strings.TrimSpace(seg))
		if seg == "" || genericSlug[seg] {
			continue
		}
		if cut, _, ok := strings.Cut(seg, "."); ok {
			seg = cut
		}
		return seg
	}
	if company := strings.ToLower(strings.TrimSpace(parsed.Query().Get("company"))); company != "" {
		return company
	}
	return ""
}

// SameClaim reports whether a maker website claims a seeded listing.
// Brand domains match on the host. Shared portals match on the host and the
// program slug, so the portal host alone does not verify every program there.
func SameClaim(claimURL, seedURL string) bool {
	claimHost := WebsiteHost(claimURL)
	seedHost := WebsiteHost(seedURL)
	if claimHost == "" || seedHost == "" || claimHost != seedHost {
		return false
	}
	if portalDomain(claimHost) == "" {
		return true
	}
	claimSlug := programSlug(claimURL)
	seedSlug := programSlug(seedURL)
	if claimSlug == "" || seedSlug == "" {
		return false
	}
	return claimSlug == seedSlug
}

// CommissionQuote is the verbatim payout_quote, otherwise payout, otherwise
// the commission field. fonte is appended as the citation URL.
func CommissionQuote(p Program) (quote, fonte, text string) {
	quote = strings.TrimSpace(firstNonEmpty(p.PayoutQuote, p.Payout, p.Commission))
	fonte = SourceURL(p)
	switch {
	case quote == "" && fonte == "":
		return "", "", ""
	case quote == "":
		return "", fonte, fonte
	case fonte == "":
		return quote, "", quote
	default:
		return quote, fonte, quote + " — " + fonte
	}
}

// Checked parses last_checked as a date. An empty or unreadable value is nil.
func Checked(p Program) *time.Time {
	s := strings.TrimSpace(p.LastChecked)
	if s == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil
	}
	return &t
}

// CommissionStored is the commission text to persist. When the quote's
// numbers are not in the source, the row is still stored: text is empty and
// source is the citation URL.
func CommissionStored(p Program) (text, source string, withheld bool) {
	quote, fonte, _ := CommissionQuote(p)
	if ClaimsReason(p) != "" {
		return "", fonte, true
	}
	return quote, fonte, false
}

// ClaimsReason returns commission_not_in_source when a commission or cookie
// number we would store does not appear verbatim in the source excerpts.
// An empty string means the quote can be stored.
func ClaimsReason(p Program) string {
	source := joinNonEmpty(p.PayoutQuote, p.CookieQuote, p.Commission)
	shown := firstNonEmpty(p.PayoutQuote, p.Payout, p.Commission)
	if strings.TrimSpace(source) == "" {
		source = shown
	}
	if p.CookieDays != nil {
		shown = strings.TrimSpace(shown) + "\n" + strconv.Itoa(*p.CookieDays)
	}
	if strings.TrimSpace(shown) == "" {
		return ""
	}
	reason, _ := entry.CheckPageClaims(entry.PageDocument{OK: true, Body: source}, entry.PageClaimInput{Terms: shown})
	if reason != "" {
		return ReasonCommissionNotInSource
	}
	return ""
}

// CookieDays is the cookie length when that number is part of a quote that
// passed ClaimsReason. Zero means the file did not name a cookie length.
func CookieDays(p Program) int {
	if p.CookieDays == nil || *p.CookieDays < 0 {
		return 0
	}
	return *p.CookieDays
}

// Keywords splits a category into search tokens. The word partner is dropped.
func Keywords(category string) []string {
	category = PublicCopy(category)
	parts := strings.Fields(strings.NewReplacer("-", " ", "/", " ").Replace(category))
	if len(parts) == 0 {
		return []string{}
	}
	return parts
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func joinNonEmpty(values ...string) string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return strings.Join(out, "\n")
}

// VictorSite reports whether domain is in ALLAGIO_VICTOR_DOMAINS.
// An empty list matches no site, so a joined listing cannot be placed.
func VictorSite(domain string) bool {
	host := WebsiteHost(domain)
	if host == "" {
		host = strings.ToLower(strings.TrimSpace(domain))
	}
	if host == "" {
		return false
	}
	for _, part := range strings.Split(os.Getenv("ALLAGIO_VICTOR_DOMAINS"), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.EqualFold(part, host) || WebsiteHost(part) == host {
			return true
		}
	}
	return false
}

// PlacementAllowed is false for a joined listing outside Victor's properties.
func PlacementAllowed(scope, domain string) bool {
	if scope != "victor" {
		return true
	}
	return VictorSite(domain)
}
