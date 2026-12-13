package seedcatalog

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"affilio-api/internal/catalogtax"
)

// ExpansionRow is one line of catalog/expansion.jsonl. category is a taxonomy
// slug. commission_quote is the verbatim source sentence. why and why_url
// are demand evidence kept on the program. They are not listing-card fields.
type ExpansionRow struct {
	ID              string  `json:"id"`
	Programma       string  `json:"programma"`
	Vendor          string  `json:"vendor"`
	BrandDomain     string  `json:"brand_domain"`
	Category        string  `json:"category"`
	SourceURL       string  `json:"source_url"`
	CommissionQuote string  `json:"commission_quote"`
	Fonte           string  `json:"fonte"`
	CookieQuote     *string `json:"cookie_quote"`
	LastChecked     string  `json:"last_checked"`
	ApplyURL        string  `json:"apply_url"`
	Why             string  `json:"why"`
	WhyURL          string  `json:"why_url"`
}

// ParseExpansionFile reads a JSONL file. A missing file is an empty import.
func ParseExpansionFile(path string) ([]Program, []Action, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	defer f.Close()
	return ParseExpansion(f)
}

// ParseExpansion reads JSONL. A row with no source_url, no verbatim
// commission_quote, an unknown category, or a tracked apply URL is rejected
// and is not returned as a program. A JSON syntax error fails the file.
func ParseExpansion(r io.Reader) ([]Program, []Action, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var rows []ExpansionRow
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var row ExpansionRow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return nil, nil, fmt.Errorf("expansion line %d: %w", lineNo, err)
		}
		rows = append(rows, row)
	}
	if err := sc.Err(); err != nil {
		return nil, nil, err
	}
	programs, rejected := ProgramsFromExpansion(rows)
	return programs, rejected, nil
}

// ProgramsFromExpansion validates expansion rows with expansionProgram.
// ParseExpansion and the admin catalog document both use it.
func ProgramsFromExpansion(rows []ExpansionRow) ([]Program, []Action) {
	var programs []Program
	var rejected []Action
	for i, row := range rows {
		program, action, ok := expansionProgram(row)
		if !ok {
			if action.ID == "" {
				action.ID = fmt.Sprintf("row-%d", i+1)
			}
			rejected = append(rejected, action)
			continue
		}
		programs = append(programs, program)
	}
	return programs, rejected
}

func expansionProgram(row ExpansionRow) (Program, Action, bool) {
	id := strings.TrimSpace(row.ID)
	reject := func(detail string) (Program, Action, bool) {
		return Program{}, Action{ID: id, Kind: "reject", Detail: detail}, false
	}
	if strings.TrimSpace(row.SourceURL) == "" {
		return reject("no_source_url")
	}
	if strings.TrimSpace(row.CommissionQuote) == "" {
		return reject("no_commission_quote")
	}
	if !catalogtax.Known(strings.TrimSpace(row.Category)) {
		return reject("category")
	}
	if TrackingApplyURL(row.SourceURL) || TrackingApplyURL(row.ApplyURL) {
		return reject("referral_link")
	}
	fonte := strings.TrimSpace(row.Fonte)
	if fonte == "" {
		fonte = strings.TrimSpace(row.SourceURL)
	}
	cookie := ""
	if row.CookieQuote != nil {
		cookie = *row.CookieQuote
	}
	return Program{
		ID:          id,
		Programma:   row.Programma,
		Vendor:      row.Vendor,
		BrandDomain: row.BrandDomain,
		Taxonomy:    strings.TrimSpace(row.Category),
		PayoutQuote: row.CommissionQuote,
		Fonte:       fonte,
		CookieQuote: cookie,
		LastChecked: row.LastChecked,
		ApplyURL:    row.ApplyURL,
		Why:         strings.TrimSpace(row.Why),
		WhyURL:      strings.TrimSpace(row.WhyURL),
	}, Action{}, true
}

// TrackingApplyURL reports a URL that carries a referral or campaign
// parameter. Those URLs are never stored. A language parameter such as
// forceLang is not a referral.
func TrackingApplyURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.RawQuery == "" {
		return false
	}
	for key := range parsed.Query() {
		if trackingParam(key) {
			return true
		}
	}
	return false
}

func trackingParam(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	switch k {
	case "ref", "referrer", "referral", "aff", "affiliate", "affid", "via",
		"gsxid", "gspk", "gclid", "fbclid", "fpr", "irclickid", "ref_id", "partner":
		return true
	}
	if strings.HasPrefix(k, "utm_") {
		return true
	}
	// A name that contains ref, aff, or click is a referral or click id
	// even when the network is not in the list above. forceLang does not.
	return strings.Contains(k, "ref") || strings.Contains(k, "aff") || strings.Contains(k, "click")
}
