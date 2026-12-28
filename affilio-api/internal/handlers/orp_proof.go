package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"affilio-api/internal/config"
	"affilio-api/internal/database"
	"affilio-api/internal/orp"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

// proofFetchFunc reads a public page and reports its HTTP status so a check
// can tell unreachable (no answer at all) from not_public (a wall).
type proofFetchFunc func(ctx context.Context, rawURL string) (body string, status int, ok bool)

// FetchProof fetches a proof_url page for obligation verification. Nil uses
// the SSRF-guarded readiness fetcher. On ORPHost in orp_host.go.

func (h *ORPHost) proofFetch() proofFetchFunc {
	if h.FetchProof != nil {
		return h.FetchProof
	}
	return (&services.ReadinessEngine{}).FetchPublicPage
}

// proofVerdict is one check's outcome: the receipt result, the public found
// facts, the failure reason, and whether the obligation itself may move to a
// terminal state. A page that cannot be read proves nothing either way, so
// transient failures keep the obligation claimed.
type proofVerdict struct {
	result      string
	found       map[string]any
	reason      string
	terminal    bool
	testFixture bool
}

// trackEntry is the one tracking row a place obligation mints at activate.
type trackEntry struct {
	Obligation  string `json:"obligation"`
	Token       string `json:"token"`
	Destination string `json:"destination"`
	Status      string `json:"status"`
	Code        string `json:"code"`
}

// trackingEntry finds the tracking row minted for one obligation in the
// deal's tracking document (0.3 column or the 0.4 parties doc).
func trackingEntry(deal database.ORPDeal, obligationID string) *trackEntry {
	raw := deal.Tracking
	if len(deal.Parties) > 0 && string(deal.Parties) != "null" {
		raw = deal.Parties
	}
	var doc struct {
		Tracking []trackEntry `json:"tracking"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	for i := range doc.Tracking {
		if doc.Tracking[i].Obligation == obligationID {
			return &doc.Tracking[i]
		}
	}
	return nil
}

// proofMethod picks the receipt method an execute proof_url earns: the
// platform's own check for X and YouTube pages when listed, else proof_url,
// else none (the execute stays a bare claim).
func proofMethod(obligation map[string]any, proofURL string) (method, fetchURL string) {
	if orp.ProofAllows(obligation, "platform_check") {
		if embed, xHost := xStatusEmbedURL(proofURL); xHost && embed != "" {
			return "platform_check", embed
		}
		if embed := youtubeEmbedURL(proofURL); embed != "" {
			return "platform_check", embed
		}
	}
	if orp.ProofAllows(obligation, "proof_url") {
		return "proof_url", proofURL
	}
	return "", ""
}

// youtubeEmbedURL maps a YouTube watch or share URL to its public oEmbed
// endpoint, matching the preview fetcher's choice.
func youtubeEmbedURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	yt := host == "youtube.com" || host == "youtu.be" ||
		strings.HasSuffix(host, ".youtube.com") || strings.HasSuffix(host, ".youtu.be")
	if !yt {
		return ""
	}
	return "https://www.youtube.com/oembed?format=json&url=" + url.QueryEscape(rawURL)
}

// runProof fetches the page and evaluates the obligation's evidence on it.
// method is proof_url or platform_check; the embed URL is already resolved.
func (h *ORPHost) runProof(ctx context.Context, fetch proofFetchFunc, method, fetchURL, proofURL string, obligation, terms map[string]any, origin string, deal database.ORPDeal) proofVerdict {
	body, status, ok := fetch(ctx, fetchURL)
	if !ok {
		reason := "unreachable"
		if status >= 400 {
			reason = "not_public"
		}
		return proofVerdict{result: "failed", reason: reason, found: map[string]any{}}
	}
	found, missing := proofEvidence(body, method, proofURL, obligation, terms, origin, deal)
	verdict := proofVerdict{result: "verified", found: found, terminal: true}
	if missing != "" {
		verdict.result = "failed"
		verdict.reason = missing
	}
	return verdict
}

// embedText unwraps an oEmbed reply: the html field carries the post markup
// for X; every field is searchable text for YouTube.
func embedText(body string) (string, bool) {
	var doc map[string]any
	if json.Unmarshal([]byte(body), &doc) != nil {
		return "", false
	}
	if htmlText, _ := doc["html"].(string); htmlText != "" {
		return htmlText, true
	}
	return body, true
}

// proofEvidence checks the obligation's required elements on the fetched
// page. found carries only the schema's public keys; missing names the
// receipt reason when something required is absent.
func proofEvidence(page, method, proofURL string, obligation, terms map[string]any, origin string, deal database.ORPDeal) (map[string]any, string) {
	embedded := false
	if method == "platform_check" {
		if embed, ok := embedText(page); ok {
			page, embedded = embed, true
		}
	}
	action, _ := obligation["action"].(string)
	found := map[string]any{}
	switch action {
	case "place":
		return placeEvidence(readPlacePage(page, embedded), obligation, terms, origin, proofURL, deal)
	case "repost":
		target, _ := obligation["target"].(string)
		if pageHasTarget(page, target) {
			found["target"] = true
			return found, ""
		}
		return found, "not_found"
	case "comment":
		return commentEvidence(page, obligation)
	}
	return found, "not_found"
}

func placeEvidence(page placePage, obligation, terms map[string]any, origin, proofURL string, deal database.ORPDeal) (map[string]any, string) {
	content, _ := obligation["content"].(map[string]any)
	found := map[string]any{}
	obligationID, _ := obligation["id"].(string)
	direct, _ := content["direct"].(bool)
	if direct {
		destination, _ := obligation["destination"].(string)
		dest, rel := page.directLink(destination)
		if dest {
			found["destination"] = true
			found["rel"] = rel
		} else {
			return found, "link_missing"
		}
		if !rel {
			return found, "rel_missing"
		}
	} else {
		entry := trackingEntry(deal, obligationID)
		if entry == nil {
			return found, "link_missing"
		}
		if entry.Token != "" && page.trackingLink(entry.Token, origin, proofURL) {
			found["link"] = true
		}
		if entry.Code != "" && strings.Contains(page.text, entry.Code) {
			found["code"] = true
		}
		if len(found) == 0 {
			return found, "link_missing"
		}
	}
	text := foldPlaceText(page.text)
	if label := orp.DisclosureLabel(terms); label != "" {
		if !strings.Contains(text, foldPlaceText(label)) {
			return found, "disclosure_missing"
		}
		found["disclosure"] = true
	}
	copy, _ := content["copy"].(string)
	phrases, _ := content["must_include"].([]any)
	if copy != "" || len(phrases) != 0 {
		if copy != "" && !strings.Contains(text, foldPlaceText(copy)) {
			return found, "content_mismatch"
		}
		for _, phrase := range phrases {
			if want := foldPlaceText(str(phrase)); want == "" || !strings.Contains(text, want) {
				return found, "content_mismatch"
			}
		}
		found["content"] = true
	}
	return found, ""
}

// commentEvidence checks a comment obligation: the comment's own text when
// content fixes it, else a link to the target.
func commentEvidence(page string, obligation map[string]any) (map[string]any, string) {
	found := map[string]any{}
	content, _ := obligation["content"].(map[string]any)
	if copy, _ := content["copy"].(string); copy != "" {
		if containsFold(page, copy) {
			found["content"] = true
			return found, ""
		}
		return found, "content_mismatch"
	}
	if phrases, ok := content["must_include"].([]any); ok && len(phrases) > 0 {
		for _, phrase := range phrases {
			text, _ := phrase.(string)
			if text == "" || !containsFold(page, text) {
				return found, "content_mismatch"
			}
		}
		found["content"] = true
		return found, ""
	}
	target, _ := obligation["target"].(string)
	if target != "" && pageHasTarget(page, target) {
		found["target"] = true
		return found, ""
	}
	return found, "not_found"
}

// pageHasTarget reports whether the page carries the target URL itself, its
// canonical form, or — for an X status — the status id.
func pageHasTarget(page, target string) bool {
	if target == "" {
		return false
	}
	if strings.Contains(page, target) {
		return true
	}
	canonical := strings.TrimRight(strings.SplitN(target, "?", 2)[0], "/")
	if canonical != target && strings.Contains(page, canonical) {
		return true
	}
	if id := xStatusID(target); id != "" && strings.Contains(page, "status/"+id) {
		return true
	}
	return false
}

// xStatusID extracts the digits of an X/Twitter status URL path.
func xStatusID(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || !xHosts[strings.ToLower(u.Hostname())] {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 3 || parts[1] != "status" {
		return ""
	}
	for _, r := range parts[2] {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return parts[2]
}

func foldText(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

func containsFold(page, text string) bool {
	return strings.Contains(foldText(page), foldText(text))
}

func foldPlaceText(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '‘', '’', '‚', '‛', '‹', '›':
			return '\''
		case '“', '”', '„', '‟', '«', '»':
			return '"'
		}
		if unicode.Is(unicode.Pd, r) || r == '−' {
			return '-'
		}
		return r
	}, foldText(s))
}

type placePage struct {
	text, base, looseLinks string
	anchors                []placeAnchor
}

type placeAnchor struct {
	href, rel string
}

var hiddenStyle = regexp.MustCompile(`(?i)(?:^|;)\s*(?:display\s*:\s*none|visibility\s*:\s*hidden)\s*(?:!\s*important\s*)?(?:;|$)`)

func readPlacePage(page string, embedded bool) placePage {
	// Platforms can rewrite the href while leaving the original address in the post.
	if !htmlTagPattern.MatchString(page) {
		return placePage{text: page, looseLinks: page}
	}
	var out placePage
	if embedded {
		out.looseLinks = page
	}
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return out
	}
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			text.WriteString(n.Data)
		case html.ElementNode:
			switch n.Data {
			case "head":
				out.base = placeBase(n)
				return
			case "script", "style", "template", "noscript":
				return
			}
			for _, attr := range n.Attr {
				if attr.Key == "hidden" || (attr.Key == "style" && hiddenStyle.MatchString(attr.Val)) {
					return
				}
			}
			switch n.Data {
			case "a":
				if href := strings.TrimSpace(placeAttr(n, "href")); href != "" {
					out.anchors = append(out.anchors, placeAnchor{href, placeAttr(n, "rel")})
				}
			case "br", "hr", "p", "div", "section", "article", "header", "footer", "main", "aside", "nav",
				"li", "ul", "ol", "dl", "dt", "dd", "blockquote", "figure", "figcaption", "pre", "address",
				"h1", "h2", "h3", "h4", "h5", "h6", "td", "th", "tr", "table":
				text.WriteByte(' ')
				defer text.WriteByte(' ')
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	out.text = text.String()
	return out
}

func placeAttr(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func placeBase(head *html.Node) string {
	for child := head.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && child.Data == "base" {
			if href := placeAttr(child, "href"); href != "" {
				return href
			}
		}
	}
	return ""
}

func sameHost(a, b *url.URL) bool {
	host := func(u *url.URL) string {
		name := u.Host
		if (u.Scheme == "https" && u.Port() == "443") || (u.Scheme == "http" && u.Port() == "80") {
			name = u.Hostname()
		}
		return strings.TrimPrefix(strings.ToLower(name), "www.")
	}
	return host(a) == host(b)
}

func (p placePage) trackingLink(token, origin, proofURL string) bool {
	path := "/go/" + token
	if strings.Contains(p.looseLinks, path) {
		return true
	}
	post, err := url.Parse(proofURL)
	if err != nil {
		return false
	}
	base := post
	if p.base != "" {
		if u, err := base.Parse(p.base); err == nil {
			base = u
		}
	}
	for _, a := range p.anchors {
		u, err := base.Parse(a.href)
		if err != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
			continue
		}
		linked := strings.TrimSuffix(u.Path, "/")
		// WordPress also publishes /go/ on the publisher's own site, which can
		// be installed in a folder.
		if strings.HasSuffix(linked, path) && sameHost(u, post) {
			return true
		}
		for _, raw := range []string{origin, config.DefaultPublicBaseURL, orp.PublicHost} {
			if allowed, err := url.Parse(raw); err == nil && allowed.Host != "" && linked == path && sameHost(u, allowed) {
				return true
			}
		}
	}
	return false
}

func (p placePage) directLink(destination string) (dest, rel bool) {
	if destination == "" {
		return false, false
	}
	want := normalizeHref(destination)
	for _, a := range p.anchors {
		if normalizeHref(a.href) != want {
			continue
		}
		dest = true
		for _, r := range strings.Fields(strings.ToLower(a.rel)) {
			if r == "sponsored" || r == "nofollow" {
				return true, true
			}
		}
	}
	return dest, false
}

func normalizeHref(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return raw
	}
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/")
}

// verifyProof runs the execute-time check: the obligation's proof list names
// a fetchable method, the execute carried proof_url, and the fetch and page
// checks produce a receipt body plus the next obligation rows. It returns
// nil when this execute stays a bare claim.
func (h *ORPHost) verifyProof(ctx context.Context, origin string, deal database.ORPDeal, obligation, terms map[string]any, proofURL, obligor string, obligations []map[string]any, now time.Time) (json.RawMessage, map[string]any, string) {
	if proofURL == "" {
		return nil, nil, ""
	}
	obligationID, _ := obligation["id"].(string)
	method, fetchURL := proofMethod(obligation, proofURL)
	if method == "" {
		return nil, nil, ""
	}
	verdict, checked := h.checkProof(ctx, origin, deal, obligation, terms, method, fetchURL, proofURL)
	if !checked {
		return nil, nil, ""
	}
	at := now.UTC().Format(time.RFC3339)
	body := map[string]any{
		"obligation": obligationID,
		"result":     verdict.result,
		"method":     method,
		"at":         at,
		"url":        proofURL,
		"found":      verdict.found,
	}
	if verdict.reason != "" {
		body["reason"] = verdict.reason
	}
	keepUntil := keepEnd(obligation, now)
	if verdict.result == "verified" && !keepUntil.IsZero() {
		next := recheckSchedule(now, keepUntil, true)
		body["next_check"] = next.UTC().Format(time.RFC3339)
	}
	receiptID := orp.NewMessageID()
	rows := make([]map[string]any, 0, len(obligations))
	for _, row := range obligations {
		if row["id"] == obligationID {
			if verdict.terminal {
				// P4: a later receipt never demotes verified or waived work.
				state, _ := row["state"].(string)
				if state != "verified" && state != "waived" {
					row["state"] = verdict.result
					row["receipt"] = receiptID
					row["method"] = method
					row["url"] = proofURL
					delete(row, "unsettled")
					if verdict.result == "verified" {
						row["verified_at"] = at
						row["verified_by"] = obligor
						if !keepUntil.IsZero() {
							next := recheckSchedule(now, keepUntil, true)
							row["next_check"] = next.UTC().Format(time.RFC3339)
							row["keep_until"] = keepUntil.UTC().Format(time.RFC3339)
						}
					}
					if verdict.testFixture {
						row["test_fixture"] = true
					}
				}
			}
		}
		rows = append(rows, row)
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return nil, nil, ""
	}
	return raw, body, receiptID
}

// checkProof looks at a proof page once. It returns false when the page is not
// one this host may judge.
func (h *ORPHost) checkProof(ctx context.Context, origin string, deal database.ORPDeal, obligation, terms map[string]any, method, fetchURL, proofURL string) (proofVerdict, bool) {
	if !orp.OwnTestFixture(origin, proofURL, deal.ID, str(obligation["id"])) {
		verdict := h.runProof(ctx, h.proofFetch(), method, fetchURL, proofURL, obligation, terms, origin, deal)
		// Platforms shorten links, so a missing link on them is no proof of
		// absence while the sponsor can still be asked.
		if verdict.result == "failed" && method == "platform_check" && orp.ProofAllows(obligation, "attestation") {
			verdict.terminal = false
		}
		return verdict, true
	}
	// The fixture is owner-only, so the public fetcher cannot read it.
	// A deal that did not opt in with a TEST title stays a bare claim:
	// a failed receipt here would count against reputation.
	if !orp.TestDeal(terms) {
		return proofVerdict{}, false
	}
	page := orp.TestFixturePage(fixtureInput(deal, obligation, terms))
	found, missing := proofEvidence(page, method, proofURL, obligation, terms, origin, deal)
	verdict := proofVerdict{result: "verified", found: found, terminal: true, testFixture: true}
	if missing != "" {
		verdict.result, verdict.reason = "failed", missing
	}
	return verdict, true
}

// keepEnd reads the obligation's keep duration against the verify time.
func keepEnd(obligation map[string]any, at time.Time) time.Time {
	keep, _ := obligation["keep"].(string)
	if keep == "" {
		return time.Time{}
	}
	dur, ok := orp.ParseISODuration(keep)
	if !ok {
		return time.Time{}
	}
	return at.Add(dur)
}

// recheckSchedule picks the next check inside P6: one day after
// verification, then weekly, and at the end of keep.
func recheckSchedule(now, keepUntil time.Time, first bool) time.Time {
	step := 7 * 24 * time.Hour
	if first {
		step = 24 * time.Hour
	}
	next := now.Add(step)
	if next.After(keepUntil) {
		return keepUntil
	}
	return next
}

// receiptInbox builds one receipt envelope per party owner on the deal, the
// same delivery a link receipt uses.
func receiptInbox(dns, from, re, dealID, version string, parties []outcomeParty, body map[string]any, receiptID string, now time.Time) []database.ORPInboxItem {
	out := make([]database.ORPInboxItem, 0, len(parties))
	seen := map[string]bool{}
	for _, target := range parties {
		if target.owner == "" || seen[target.owner] {
			continue
		}
		seen[target.owner] = true
		doc := orp.ReceiptMessage(dns, target.party, re, dealID, body, now)
		doc["from"] = from
		doc["id"] = receiptID
		if version == orp.Version04 {
			doc["orp"] = orp.Version04
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			continue
		}
		var value any
		if err := json.Unmarshal(raw, &value); err == nil {
			if _, problem, ok := orp.ParseEnvelope(value); !ok {
				log.Printf("orp receipt deal %s party %s skipped: %s", dealID, target.party, problem.Message)
				continue
			}
		}
		out = append(out, database.ORPInboxItem{OwnerID: target.owner, Message: raw})
	}
	return out
}

// dealProofParties lists every party owner a receipt reaches: offerer and
// acceptor on a 0.3 row, seat owners on a 0.4 row.
func dealProofParties(deal database.ORPDeal) (parties []outcomeParty, version string) {
	version = orp.Version
	if len(deal.Parties) > 0 && string(deal.Parties) != "null" {
		if doc, err := orp.DecodeMany(deal.Parties); err == nil {
			return outcomeParties(deal, doc, orp.Version04), orp.Version04
		}
	}
	return outcomeParties(deal, orp.Many{}, orp.Version), orp.Version
}

// receipt handles a party-sent receipt (§13 P2). The host issues every
// method except attestation; only the obligor's counterparty may attest, and
// an attestation moves the obligation within the deal only.
func (h *ORPHost) receipt(c *gin.Context, dns string, msg orp.Message, hash, ownerID string) {
	deal, party, ok := h.partyDeal(c, dns, msg, hash, ownerID)
	if !ok {
		return
	}
	if method, _ := msg.Body["method"].(string); method != "attestation" {
		h.finish(c, msg, hash, http.StatusForbidden, h.errorDoc(dns, msg, orp.Problem{Status: http.StatusForbidden, Code: "forbidden", Message: "Only the host issues this receipt."}), database.ORPEffect{})
		return
	}
	obligationID, _ := msg.Body["obligation"].(string)
	result, _ := msg.Body["result"].(string)
	now, prior := h.now(), deal.UpdatedAt
	problem, err := attest(&deal, obligationID, party, result, msg.ID, now)
	if err != nil {
		h.writeProblem(c, dns, msg.From, msg.ID, internalProblem(), false)
		return
	}
	if problem != nil {
		h.finish(c, msg, hash, problem.Status, h.errorDoc(dns, msg, *problem), database.ORPEffect{})
		return
	}
	effect := database.ORPEffect{
		UpdateDealID:      deal.ID,
		UpdateObligations: deal.Obligations,
		ExpectUpdatedAt:   prior,
		UpdatedAt:         now.UTC(),
		Inbox:             causedBy(h.dealInbox(dns, msg.ID, deal, now), party, nil),
	}
	effect.Inbox = append(effect.Inbox, h.forwardInbox(msg, deal)...)
	effect.Inbox = append(effect.Inbox, h.ownCopy(msg, ownerID)...)
	if h.finishDeal(c, dns, msg, hash, party, deal, now, effect) {
		h.advanceDisputes(c.Request.Context(), dns, deal.ID)
	}
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// fixtureInput builds the owner-only test page from the obligation and the
// tracking row minted for it.
func fixtureInput(deal database.ORPDeal, obligation, terms map[string]any) orp.FixtureInput {
	id, _ := obligation["id"].(string)
	dest, _ := obligation["destination"].(string)
	target, _ := obligation["target"].(string)
	content, _ := obligation["content"].(map[string]any)
	direct, _ := content["direct"].(bool)
	copy, _ := content["copy"].(string)
	var phrases []string
	if raw, ok := content["must_include"].([]any); ok {
		for _, item := range raw {
			if text, ok := item.(string); ok && text != "" {
				phrases = append(phrases, text)
			}
		}
	}
	in := orp.FixtureInput{
		Obligation: id, Disclosure: orp.DisclosureLabel(terms), Destination: dest,
		Direct: direct, Target: target, Copy: copy, MustInclude: phrases,
	}
	if entry := trackingEntry(deal, id); entry != nil {
		in.Token = entry.Token
		in.Code = entry.Code
	}
	return in
}

// renderedTestFixture is the in-process page for a TEST deal's own fixture.
// Recheck cannot HTTP-fetch an owner-only URL.
func renderedTestFixture(dns string, deal database.ORPDeal, terms, obligation map[string]any, proofURL string) (string, bool) {
	host, id, ob, matched := orp.SplitTestFixture(proofURL)
	obligationID, _ := obligation["id"].(string)
	if !matched || !strings.EqualFold(host, dns) || id != deal.ID || ob != obligationID || !orp.TestDeal(terms) {
		return "", false
	}
	return orp.TestFixturePage(fixtureInput(deal, obligation, terms)), true
}
