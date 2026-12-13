package orp

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// Version04 is the many-party version this host speaks beside 0.3.
	Version04   = "0.4"
	freshWindow = 90 * 24 * time.Hour
)

var (
	partyRoles = map[string]bool{
		"offerer": true, "acceptor": true, "curator": true, "facilitator": true,
		"service": true, "signer": true, "member": true,
	}
	piiKeys = map[string]bool{
		"email": true, "name": true, "phone": true, "address": true,
		"given_name": true, "family_name": true, "tax_id": true, "ssn": true, "dob": true,
	}
	reservedHolders = map[string]bool{
		"host": true, "offerrails": true, "hostedapi": true,
	}
	offerV4Keys = map[string]bool{
		"id": true, "terms": true, "terms_hash": true, "limit": true, "note": true,
		"expires": true, "parties": true, "confirm": true,
	}
	termsV4Keys = map[string]bool{
		"title": true, "kind": true, "obligations": true, "categories": true,
		"disclosure": true, "starts": true, "ends": true,
		"checked_at": true, "expires_at": true, "claims": true,
	}
	// clientExact are product tokens that match the whole token only.
	// node must not match nodebb. java must not match a longer name.
	clientExact = []string{"node", "undici", "java", "ptst"}
	// clientPrefixes are product-token prefixes. A hit is class bot.
	// Longer names come first. A device name inside parentheses is not a product token.
	clientPrefixes = []string{
		"python-requests", "python-urllib", "go-http-client", "facebookexternalhit",
		"mediapartners-google", "google-inspectiontool", "google-read-aloud",
		"googleother", "chrome-lighthouse", "apache-httpclient", "skypeuripreview",
		"adsbot-google", "storebot-google", "headlesschrome", "uptimerobot",
		"node-fetch", "headless", "lighthouse", "iframely", "pingdom", "datadog",
		"libwww", "scrapy", "okhttp", "axios", "postman", "wget", "curl",
	}
)

// HolderKey compares a deposit holder after lowercasing and stripping
// spaces, hyphens, underscores, and dots.
func HolderKey(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		if r == ' ' || r == '-' || r == '_' || r == '.' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Seat is one party on a stored 0.4 deal. Owner and Fills stay off the wire.
type Seat struct {
	ID       string         `json:"id"`
	Owner    string         `json:"owner,omitempty"`
	Role     string         `json:"role"`
	Required bool           `json:"required"`
	Signed   bool           `json:"signed"`
	Terms    map[string]any `json:"terms,omitempty"`
	Identity map[string]any `json:"identity,omitempty"`
	Fills    string         `json:"fills,omitempty"`
}

// Vacancy is a required seat that left. It clears only when the replacement
// seated for this id signs.
type Vacancy struct {
	ID   string `json:"id"`
	Role string `json:"role"`
}

// Track is one minted link. The token stays in storage. The wire link is built
// from it, so a rolled-back transaction cannot leave an orphan redirect.
type Track struct {
	Obligation  string `json:"obligation"`
	Token       string `json:"token"`
	Destination string `json:"destination"`
	Status      string `json:"status"`
	Param       string `json:"param"`
	Alias       string `json:"alias,omitempty"`
}

// Click is one redirect. Shares name parties. At is the UTC timestamp of this
// click. No address, user agent, or referrer.
type Click struct {
	ID         string `json:"id"`
	Obligation string `json:"obligation"`
	Class      string `json:"class"`
	Own        bool   `json:"own,omitempty"`
	Shares     []any  `json:"shares"`
	At         string `json:"at,omitempty"`
}

// Approval records who approved one waiting step. By is agent or owner.
// agent is the waiting party's bearer. owner is the signed-in owner.
// An agent approval is never a person's approval.
type Approval struct {
	Party string `json:"party"`
	Step  string `json:"step"`
	By    string `json:"approved_by"`
}

// LinkReceipt is the link verification stored beside the tracking entry.
// ID is the receipt message. No address, user agent, or referrer.
type LinkReceipt struct {
	Obligation string `json:"obligation"`
	ID         string `json:"id"`
	Method     string `json:"method"`
	VerifiedAt string `json:"verified_at"`
}

// ClickReadout is the counted view of one obligation. clicks is the number of
// human clicks. Bot, preview, test, and repeat clicks are left out. click_share sums
// each party's percent or amount across the counted clicks, in seat order.
// A percent is stored as an integer from 0 to 100, and the sum is that
// integer divided by 100, so 50 twice is 1.0. An amount_minor stays an integer
// sum. The result has no address, user agent, or referrer.
func ClickReadout(doc Many, obligation string) (clicks int, share []any) {
	type acc struct {
		percent    int
		amount     int
		currency   string
		hasPercent bool
		hasAmount  bool
	}
	byParty := map[string]*acc{}
	order := make([]string, 0, len(doc.Seats))
	remember := func(party string) *acc {
		if party == "" {
			return nil
		}
		if row := byParty[party]; row != nil {
			return row
		}
		row := &acc{}
		byParty[party] = row
		order = append(order, party)
		return row
	}
	for _, seat := range doc.Seats {
		row := &acc{}
		if _, ok := wholeNumber(seat.Terms["percent"]); ok {
			row.hasPercent = true
		}
		if amount, ok := seat.Terms["amount"].(map[string]any); ok {
			if _, ok := wholeNumber(amount["amount_minor"]); ok {
				row.hasAmount = true
			}
			if currency, _ := amount["currency"].(string); currency != "" {
				row.currency = currency
			}
		}
		if !row.hasPercent && !row.hasAmount {
			continue
		}
		byParty[seat.ID] = row
		order = append(order, seat.ID)
	}
	for _, click := range doc.Clicks {
		if click.Class != "human" || click.Obligation != obligation {
			continue
		}
		clicks++
		for _, item := range click.Shares {
			one, _ := item.(map[string]any)
			row := remember(oneString(one, "party"))
			if row == nil {
				continue
			}
			if n, ok := wholeNumber(one["percent"]); ok {
				row.percent += n
				row.hasPercent = true
			}
			if n, ok := wholeNumber(one["amount_minor"]); ok {
				row.amount += n
				row.hasAmount = true
			}
			if currency := oneString(one, "currency"); currency != "" {
				row.currency = currency
			}
		}
	}
	share = make([]any, 0, len(order))
	for _, party := range order {
		row := byParty[party]
		item := map[string]any{"party": party}
		if row.hasPercent {
			item["percent"] = fixedPercent(row.percent)
		}
		if row.hasAmount {
			item["amount_minor"] = row.amount
			if row.currency != "" {
				item["currency"] = row.currency
			}
		}
		share = append(share, item)
	}
	return clicks, share
}

func oneString(row map[string]any, key string) string {
	if row == nil {
		return ""
	}
	text, _ := row[key].(string)
	return text
}

func wholeNumber(value any) (int, bool) {
	n, ok := asFloat(value)
	if !ok || n != float64(int(n)) || n < 0 || n > 1e9 {
		return 0, false
	}
	return int(n), true
}

func fixedPercent(percentPoints int) json.Number {
	whole := percentPoints / 100
	frac := percentPoints % 100
	if frac%10 == 0 {
		return json.Number(fmt.Sprintf("%d.%d", whole, frac/10))
	}
	return json.Number(fmt.Sprintf("%d.%02d", whole, frac))
}

// Many is the nullable parties document. A 0.3 row leaves the column NULL.
type Many struct {
	Seats        []Seat        `json:"seats"`
	Vacancies    []Vacancy     `json:"vacancies,omitempty"`
	Tracking     []Track       `json:"tracking,omitempty"`
	Clicks       []Click       `json:"clicks,omitempty"`
	LinkReceipts []LinkReceipt `json:"link_receipts,omitempty"`
	Approvals    []Approval    `json:"approvals,omitempty"`
	Live         bool          `json:"live"`
	Round        int           `json:"round"`
}

// DecodeMany reads a stored parties document.
func DecodeMany(raw json.RawMessage) (Many, error) {
	var doc Many
	if len(raw) == 0 {
		return doc, nil
	}
	err := json.Unmarshal(raw, &doc)
	return doc, err
}

// Canonical returns the party object that enters the deal hash.
// signed, owner, and fills are not part of it.
func (s Seat) Canonical() map[string]any {
	item := map[string]any{"id": s.ID, "role": s.Role, "required": s.Required}
	if len(s.Terms) > 0 {
		item["terms"] = s.Terms
	}
	if len(s.Identity) > 0 {
		item["identity"] = s.Identity
	}
	return item
}

// DealHash is the JCS SHA-256 of {terms, parties} in offer order.
func DealHash(terms map[string]any, seats []Seat) string {
	parties := make([]any, len(seats))
	for i, seat := range seats {
		parties[i] = seat.Canonical()
	}
	return ContentHash(map[string]any{"terms": terms, "parties": parties})
}

// ValidateParties applies SPEC §20.1. per, hours, and deposit are not amounts.
func ValidateParties(parties []any, hostID string) (Problem, bool) {
	if len(parties) < 2 || len(parties) > 16 {
		return Invalid("A deal has 2 to 16 parties.", "/body/parties"), true
	}
	ids := map[string]bool{}
	percentSum := 0
	percentCount := 0
	fixedCount := 0
	offerers := 0
	acceptors := 0
	required := 0
	hostKey := HolderKey(hostID)
	for index, item := range parties {
		field := "/body/parties/" + itoa(index)
		party, ok := item.(map[string]any)
		if !ok {
			return Invalid("A party is an object.", field), true
		}
		id, _ := party["id"].(string)
		if !partyPattern.MatchString(id) || ids[id] {
			return Invalid("Party ids are unique.", field+"/id"), true
		}
		ids[id] = true
		role, _ := party["role"].(string)
		if !partyRoles[role] {
			return Invalid("The message is not valid ORP 0.4.", field+"/role"), true
		}
		req, ok := party["required"].(bool)
		if !ok {
			return Invalid("The message is not valid ORP 0.4.", field+"/required"), true
		}
		if req {
			required++
		}
		if role == "offerer" {
			offerers++
		}
		if role == "acceptor" {
			acceptors++
		}
		if offerers > 1 || acceptors > 1 {
			return Invalid("A deal has at most one offerer and one acceptor.", field), true
		}
		for key := range party {
			if piiKeys[key] {
				return Invalid("A deal stores no personal data.", field+"/"+escapePointer(key)), true
			}
			switch key {
			case "id", "role", "required", "terms", "identity":
			default:
				return Invalid("The message is not valid ORP 0.4.", field+"/"+escapePointer(key)), true
			}
		}
		if identity, present := party["identity"]; present {
			obj, ok := identity.(map[string]any)
			if !ok {
				return Invalid("Identity is a hash and an issuer name only.", field+"/identity"), true
			}
			for key := range obj {
				if key != "hash" && key != "issuer" {
					return Invalid("Identity is a hash and an issuer name only.", field+"/identity"), true
				}
			}
			hash, _ := obj["hash"].(string)
			issuer, _ := obj["issuer"].(string)
			if !hashPattern.MatchString(hash) || issuer == "" || utf8.RuneCountInString(issuer) > 64 {
				return Invalid("Identity is a hash and an issuer name only.", field+"/identity"), true
			}
		}
		terms, _ := party["terms"].(map[string]any)
		if raw, present := party["terms"]; present {
			if terms == nil {
				return Invalid("The message is not valid ORP 0.4.", field+"/terms"), true
			}
			_ = raw
		}
		for key := range terms {
			if piiKeys[key] {
				return Invalid("A deal stores no personal data.", field+"/terms/"+escapePointer(key)), true
			}
		}
		if deposit, present := terms["deposit"]; present {
			obj, _ := deposit.(map[string]any)
			holder, _ := obj["holder"].(string)
			key := HolderKey(holder)
			if obj == nil || key == "" || reservedHolders[key] || (hostKey != "" && key == hostKey) {
				return Invalid("Allagio does not hold money. A deposit term names an outside holder.", field+"/terms/deposit/holder"), true
			}
		}
		_, percent := terms["percent"]
		_, fixed := terms["amount"]
		if percent {
			n, ok := whole(terms["percent"])
			if !ok || n < 0 || n > 100 {
				return Invalid("A percent split is an integer from 0 to 100.", field+"/terms/percent"), true
			}
			percentCount++
			percentSum += n
		}
		if fixed {
			fixedCount++
		}
		if percent && fixed {
			if _, cap := terms["cap"]; !cap {
				return Invalid("A mixed percent and fixed split needs a cap on each percent term.", field+"/terms/cap"), true
			}
		}
	}
	if required == 0 {
		return Invalid("A deal needs a required party.", "/body/parties"), true
	}
	if percentCount > 0 && fixedCount > 0 {
		for index, item := range parties {
			party := item.(map[string]any)
			terms, _ := party["terms"].(map[string]any)
			if _, percent := terms["percent"]; percent {
				if _, cap := terms["cap"]; !cap {
					return Invalid("A mixed percent and fixed split needs a cap on each percent term.", "/body/parties/"+itoa(index)+"/terms/cap"), true
				}
			}
		}
		if percentSum > 100 {
			return Invalid("Percent splits over 100 are rejected.", "/body/parties"), true
		}
		return Problem{}, false
	}
	if percentCount > 0 && percentSum != 100 {
		return Invalid("Percent splits must sum to 100.", "/body/parties"), true
	}
	return Problem{}, false
}

// SignatureState is active only when every required seat is signed and no
// vacancy is open. An optional seat does not block active.
func SignatureState(seats []Seat, vacancies []Vacancy) string {
	if len(vacancies) > 0 {
		return "pending"
	}
	required := 0
	signed := 0
	for _, seat := range seats {
		if !seat.Required {
			continue
		}
		required++
		if seat.Signed {
			signed++
		}
	}
	if required > 0 && signed == required {
		return "active"
	}
	return "pending"
}

// NormalizeClaims writes checked_at and expires_at. With an empty checked set
// every existing claim stays the string unknown. Absent claims are not invented.
func NormalizeClaims(terms map[string]any, now time.Time) map[string]any {
	next := cloneMap(terms)
	checked := Stamp(now)
	expires := Stamp(now.Add(freshWindow))
	next["checked_at"] = checked
	next["expires_at"] = expires
	raw, ok := next["claims"].(map[string]any)
	if !ok {
		delete(next, "claims")
		return next
	}
	claims := map[string]any{}
	for key := range raw {
		claims[key] = "unknown"
	}
	next["claims"] = claims
	return next
}

// OfferExpired reports a 0.4 offer whose expires_at is at or before now.
// A 0.3 offer has no expires_at and stays listed.
func OfferExpired(terms map[string]any, now time.Time) bool {
	raw, _ := terms["expires_at"].(string)
	if raw == "" {
		return false
	}
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return false
	}
	return !at.After(now)
}

// ClickShares attributes one click by percent and amount only.
func ClickShares(seats []Seat) []any {
	out := make([]any, 0)
	for _, seat := range seats {
		if len(seat.Terms) == 0 {
			continue
		}
		share := map[string]any{"party": seat.ID}
		kept := false
		if _, ok := seat.Terms["percent"]; ok {
			if n, ok := whole(seat.Terms["percent"]); ok {
				share["percent"] = n
				kept = true
			}
		}
		if amount, ok := seat.Terms["amount"].(map[string]any); ok {
			if n, ok := whole(amount["amount_minor"]); ok {
				share["amount_minor"] = n
				kept = true
			}
			if currency, _ := amount["currency"].(string); currency != "" {
				share["currency"] = currency
			}
		}
		if kept {
			out = append(out, share)
		}
	}
	return out
}

// ClickClass is the one class for a redirect. The user agent string is not stored.
func ClickClass(method, ua, purpose, rawQuery string) string {
	values, _ := url.ParseQuery(rawQuery)
	if values.Get("orp_test") == "1" {
		return "test"
	}
	if strings.EqualFold(method, "HEAD") {
		return "preview"
	}
	low := strings.ToLower(purpose)
	if strings.Contains(low, "prefetch") || strings.Contains(low, "prerender") || strings.Contains(low, "preview") {
		return "preview"
	}
	if strings.TrimSpace(ua) == "" {
		return "bot"
	}
	if automationClient(ua) {
		return "bot"
	}
	return "human"
}

// automationClient is true for a known automation product token.
// A top-level token is the name before "/". Inside every parenthesis,
// including nested parentheses and the tail of an unclosed "(", a semicolon
// entry counts when it has name/version shape, when the whole entry is one
// named client, or when the entry follows "compatible" and names a crawler
// or ends in bot. The product token glued to an inner "(" counts, and so
// does a token after that group. node and undici inside a comment count
// only as name/version. CUBOT NOTE 20, preview, Linux, and U stay comment
// text. crawler, spider, and slurp match anywhere. The scan is one pass.
func automationClient(ua string) bool {
	low := strings.ToLower(ua)
	if strings.Contains(low, "crawler") || strings.Contains(low, "spider") || strings.Contains(low, "slurp") {
		return true
	}
	if strings.Contains(low, "/bot.html") || strings.HasPrefix(low, "bot.html") {
		return true
	}
	tokens := productTokens(low)
	whatsapp := false
	chrome := false
	for _, token := range tokens {
		if token == "whatsapp" {
			whatsapp = true
			continue
		}
		if token == "chrome" || token == "crios" {
			chrome = true
		}
		if botProduct(token) || namedClient(token) {
			return true
		}
	}
	// WhatsApp/2.x alone is the link preview. Chrome opened from WhatsApp
	// keeps that token beside Chrome and stays human.
	return whatsapp && !chrome
}

func botProduct(token string) bool {
	name := strings.TrimSuffix(token, ".html")
	return strings.HasSuffix(name, "bot") || strings.Contains(name, "bot-")
}

func namedClient(token string) bool {
	for _, name := range clientExact {
		if token == name {
			return true
		}
	}
	for _, name := range clientPrefixes {
		if token == name || strings.HasPrefix(token, name) {
			return true
		}
	}
	return false
}

func productTokens(ua string) []string {
	var out []string
	i := 0
	for i < len(ua) {
		if ua[i] == '(' {
			end, inner := commentSpan(ua, i)
			out = append(out, commentProducts(inner)...)
			i = end
			continue
		}
		if !isProductChar(ua[i]) {
			i++
			continue
		}
		j := i + 1
		for j < len(ua) && isProductChar(ua[j]) {
			j++
		}
		out = append(out, ua[i:j])
		i = j
	}
	return out
}

// commentProducts reads one parenthesis body. Semicolons split entries only
// outside an inner parenthesis. A name/version token counts. A slashless
// token counts when it is the whole entry and a named client, or when the
// entry follows compatible and the token is a named crawler or ends in bot.
// The product-character run immediately before an inner "(" counts the same
// way. node and undici count only when written as name/version.
func commentProducts(comment string) []string {
	var out []string
	type frame struct {
		compatible bool
		entryStart int
		sole       bool
		pending    string
	}
	stack := []frame{{entryStart: 0, sole: true}}
	flush := func(end int) {
		top := &stack[len(stack)-1]
		entry := comment[top.entryStart:end]
		if top.sole {
			if name, ok := soleProduct(strings.TrimSpace(entry)); ok && keepCommentToken(name, false, top.compatible) {
				out = append(out, name)
			}
		}
		top.compatible = strings.TrimSpace(entry) == "compatible"
		top.entryStart = end + 1
		top.sole = true
		top.pending = ""
	}
	for i := 0; i <= len(comment); i++ {
		if i == len(comment) {
			for {
				flush(len(comment))
				if len(stack) == 1 {
					break
				}
				stack = stack[:len(stack)-1]
				parent := &stack[len(stack)-1]
				parent.sole = false
				parent.pending = ""
			}
			break
		}
		top := &stack[len(stack)-1]
		switch comment[i] {
		case ';':
			flush(i)
		case '(':
			if top.pending != "" && keepCommentToken(top.pending, false, top.compatible) {
				out = append(out, top.pending)
			}
			if head := productRunBefore(comment, i); head != "" && keepCommentToken(head, false, top.compatible) {
				out = append(out, head)
			}
			top.sole = false
			top.pending = ""
			stack = append(stack, frame{entryStart: i + 1, sole: true})
		case ')':
			if len(stack) > 1 {
				flush(i)
				stack = stack[:len(stack)-1]
				parent := &stack[len(stack)-1]
				parent.sole = false
				parent.pending = ""
			} else {
				top.sole = false
				top.pending = ""
			}
		default:
			if comment[i] == ' ' || comment[i] == '\t' {
				continue
			}
			if !isProductChar(comment[i]) {
				if top.pending != "" && keepCommentToken(top.pending, false, top.compatible) {
					out = append(out, top.pending)
				}
				top.sole = false
				top.pending = ""
				continue
			}
			j := i + 1
			for j < len(comment) && isProductChar(comment[j]) {
				j++
			}
			name := comment[i:j]
			versioned := j < len(comment) && comment[j] == '/'
			if versioned {
				top.sole = false
				top.pending = ""
				if keepCommentToken(name, true, top.compatible) {
					out = append(out, name)
				}
			} else if top.sole && top.pending == "" {
				top.pending = name
			} else {
				if top.pending != "" && keepCommentToken(top.pending, false, top.compatible) {
					out = append(out, top.pending)
				}
				top.sole = false
				top.pending = ""
				if keepCommentToken(name, false, top.compatible) {
					out = append(out, name)
				}
			}
			i = j - 1
		}
	}
	return out
}

// keepCommentToken decides whether a comment token is an automation client.
// node and undici match only the slash form, so a device comment can say
// those words. A compatible entry counts a named crawler or a bot suffix
// without a slash. Any other slashless comment token must be a named client
// on its own.
func keepCommentToken(name string, versioned, compatible bool) bool {
	if name == "node" || name == "undici" {
		return versioned
	}
	if versioned || compatible {
		return botProduct(name) || namedClient(name)
	}
	return namedClient(name)
}

func productRunBefore(value string, open int) string {
	j := open
	for j > 0 && isProductChar(value[j-1]) {
		j--
	}
	if j == open {
		return ""
	}
	return value[j:open]
}

func soleProduct(entry string) (string, bool) {
	if entry == "" {
		return "", false
	}
	for i := 0; i < len(entry); i++ {
		if !isProductChar(entry[i]) {
			return "", false
		}
	}
	return entry, true
}

func commentSpan(ua string, open int) (int, string) {
	depth := 1
	i := open + 1
	for i < len(ua) && depth > 0 {
		switch ua[i] {
		case '(':
			depth++
		case ')':
			depth--
		}
		i++
	}
	if depth == 0 {
		return i, ua[open+1 : i-1]
	}
	return len(ua), ua[open+1:]
}

func isProductChar(c byte) bool {
	if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
		return true
	}
	switch c {
	case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	default:
		return false
	}
}

// MintTracking mints one tracked link for each place obligation that carries
// content.link or content.code. When none do, it mints one link for each
// place obligation, so both sides of a swap can prove with a tracked link.
// When the deal has no place obligation, it mints one link on the first
// obligation so a click can still be attributed. A later return to active
// does not mint again.
func MintTracking(origin, dealID string, terms map[string]any, existing []Track) []Track {
	if len(existing) > 0 {
		return existing
	}
	raw, _ := terms["obligations"].([]any)
	out := make([]Track, 0)
	for _, item := range raw {
		obj, _ := item.(map[string]any)
		if obj["action"] != "place" {
			continue
		}
		content, _ := obj["content"].(map[string]any)
		link, _ := content["link"].(bool)
		code, _ := content["code"].(bool)
		if !link && !code {
			continue
		}
		dest, _ := obj["destination"].(string)
		id, _ := obj["id"].(string)
		if dest == "" || id == "" {
			continue
		}
		out = append(out, Track{
			Obligation: id, Token: LocalID("tk"), Destination: dest,
			Status: "live", Param: "via", Alias: "ref",
		})
	}
	if len(out) == 0 {
		for _, item := range raw {
			obj, _ := item.(map[string]any)
			if obj["action"] != "place" {
				continue
			}
			id, _ := obj["id"].(string)
			if id == "" {
				continue
			}
			dest, _ := obj["destination"].(string)
			if dest == "" {
				dest = strings.TrimRight(origin, "/") + "/orp/proof/" + dealID
			}
			out = append(out, Track{
				Obligation: id, Token: LocalID("tk"), Destination: dest,
				Status: "live", Param: "via", Alias: "ref",
			})
		}
	}
	if len(out) == 0 && len(raw) > 0 {
		obj, _ := raw[0].(map[string]any)
		id, _ := obj["id"].(string)
		if id == "" {
			id = "share"
		}
		dest, _ := obj["destination"].(string)
		if dest == "" {
			dest = strings.TrimRight(origin, "/") + "/orp/proof/" + dealID
		}
		out = append(out, Track{
			Obligation: id, Token: LocalID("tk"), Destination: dest,
			Status: "live", Param: "via", Alias: "ref",
		})
	}
	return out
}

func cloneMap(in map[string]any) map[string]any {
	raw, err := json.Marshal(in)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		return map[string]any{}
	}
	return out
}

func checkOfferV4(body map[string]any) (Problem, bool) {
	if problem, bad := unknownKey(body, offerV4Keys, "/body"); bad {
		return relabel04(problem), true
	}
	if confirm, present := body["confirm"]; present {
		flag, ok := confirm.(bool)
		if !ok {
			return Invalid("The message is not valid ORP 0.4.", "/body/confirm"), true
		}
		if flag {
			if problem, bad := optionalLocal(body, "id", "/body/id"); bad {
				return relabel04(problem), true
			}
			if _, ok := body["id"].(string); !ok || body["id"] == "" {
				return Invalid("The message is not valid ORP 0.4.", "/body/id"), true
			}
			return Problem{}, false
		}
	}
	terms, ok := body["terms"].(map[string]any)
	if !ok {
		return Invalid("The message is not valid ORP 0.4.", "/body/terms"), true
	}
	if problem, bad := CheckTermsV4(terms, "/body/terms"); bad {
		return problem, true
	}
	if problem, bad := optionalHash(body, "terms_hash", "/body/terms_hash"); bad {
		return relabel04(problem), true
	}
	if problem, bad := optionalLocal(body, "id", "/body/id"); bad {
		return relabel04(problem), true
	}
	if limit, present := body["limit"]; present {
		n, ok := whole(limit)
		if !ok || n < 1 || n > 100000 {
			return Invalid("The message is not valid ORP 0.4.", "/body/limit"), true
		}
	}
	if problem, bad := optionalText(body, "note", "/body/note"); bad {
		return relabel04(problem), true
	}
	if problem, bad := optionalTimestamp(body, "expires", "/body/expires"); bad {
		return relabel04(problem), true
	}
	if parties, present := body["parties"]; present {
		raw, ok := parties.([]any)
		if !ok {
			return Invalid("The message is not valid ORP 0.4.", "/body/parties"), true
		}
		if problem, bad := ValidateParties(raw, ""); bad {
			return problem, true
		}
	}
	if problem, bad := personalIn(body, "/body"); bad {
		return relabel04(problem), true
	}
	return Problem{}, false
}

// CheckTermsV4 accepts 0.4 terms. Share obligations and party-id by values
// stay in the stored terms. 0.3 checkTerms is unchanged.
func CheckTermsV4(terms map[string]any, path string) (Problem, bool) {
	if problem, bad := unknownKey(terms, termsV4Keys, path); bad {
		return relabel04(problem), true
	}
	if problem, bad := checkTermsFrame(terms, path); bad {
		return problem, true
	}
	raw, ok := terms["obligations"].([]any)
	if !ok || len(raw) < 1 || len(raw) > 16 {
		return Invalid("The message is not valid ORP 0.4.", path+"/obligations"), true
	}
	seen := map[string]bool{}
	rest := make([]any, 0)
	for i, item := range raw {
		obj, ok := item.(map[string]any)
		if !ok {
			return Invalid("The message is not valid ORP 0.4.", path+"/obligations/"+itoa(i)), true
		}
		id, _ := obj["id"].(string)
		if !obligationPattern.MatchString(id) || seen[id] {
			return Invalid("The message is not valid ORP 0.4.", path+"/obligations/"+itoa(i)+"/id"), true
		}
		seen[id] = true
		action, _ := obj["action"].(string)
		if action == "share" {
			if problem, bad := checkShare(obj, path+"/obligations/"+itoa(i)); bad {
				return problem, true
			}
			continue
		}
		clone := cloneMap(obj)
		by, _ := clone["by"].(string)
		if !v4By(by) {
			return Invalid("The message is not valid ORP 0.4.", path+"/obligations/"+itoa(i)+"/by"), true
		}
		if by != "offerer" && by != "acceptor" {
			clone["by"] = "acceptor"
		}
		rest = append(rest, clone)
	}
	if len(rest) == 0 {
		return Problem{}, false
	}
	if len(rest) > 10 {
		for _, ob := range rest {
			one := cloneMap(terms)
			delete(one, "checked_at")
			delete(one, "expires_at")
			delete(one, "claims")
			one["obligations"] = []any{ob}
			if problem, bad := checkTerms(one, path); bad {
				return relabel04(problem), true
			}
		}
		return Problem{}, false
	}
	clone := cloneMap(terms)
	delete(clone, "checked_at")
	delete(clone, "expires_at")
	delete(clone, "claims")
	clone["obligations"] = rest
	problem, bad := checkTerms(clone, path)
	return relabel04(problem), bad
}

func checkTermsFrame(terms map[string]any, path string) (Problem, bool) {
	title, _ := terms["title"].(string)
	if title == "" || utf8.RuneCountInString(title) > 120 {
		return Invalid("The message is not valid ORP 0.4.", path+"/title"), true
	}
	if kind, present := terms["kind"]; present {
		text, ok := kind.(string)
		if !ok || !dealKinds[text] {
			return Invalid("The message is not valid ORP 0.4.", path+"/kind"), true
		}
	}
	if categories, present := terms["categories"]; present {
		if problem, bad := checkCategories(categories, path+"/categories"); bad {
			return relabel04(problem), true
		}
	}
	if disclosure, present := terms["disclosure"]; present {
		obj, ok := disclosure.(map[string]any)
		if !ok {
			return Invalid("The message is not valid ORP 0.4.", path+"/disclosure"), true
		}
		if problem, bad := checkDisclosure(obj, path+"/disclosure"); bad {
			return relabel04(problem), true
		}
	}
	for _, key := range []string{"starts", "ends", "checked_at", "expires_at"} {
		if problem, bad := optionalTimestamp(terms, key, path+"/"+key); bad {
			return relabel04(problem), true
		}
	}
	if problem, bad := personalIn(terms, path); bad {
		return relabel04(problem), true
	}
	if raw, present := terms["claims"]; present {
		if problem, bad := checkClaims(raw, path+"/claims"); bad {
			return problem, true
		}
	}
	return Problem{}, false
}

func checkClaims(value any, path string) (Problem, bool) {
	obj, ok := value.(map[string]any)
	if !ok || len(obj) > 16 {
		return Invalid("The message is not valid ORP 0.4.", path), true
	}
	for key := range obj {
		if key == "" || key[0] < 'a' || key[0] > 'z' || len(key) > 41 {
			return Invalid("The message is not valid ORP 0.4.", path+"/"+escapePointer(key)), true
		}
	}
	return Problem{}, false
}

func checkShare(obj map[string]any, path string) (Problem, bool) {
	for key := range obj {
		if key != "id" && key != "by" && key != "action" {
			return Invalid("The message is not valid ORP 0.4.", path+"/"+escapePointer(key)), true
		}
	}
	by, _ := obj["by"].(string)
	if !v4By(by) {
		return Invalid("The message is not valid ORP 0.4.", path+"/by"), true
	}
	return Problem{}, false
}

func v4By(by string) bool {
	return partyRoles[by] || partyPattern.MatchString(by)
}

func relabel04(problem Problem) Problem {
	problem.Message = strings.ReplaceAll(problem.Message, "ORP 0.3.", "ORP 0.4.")
	return problem
}

// HasCheckedAt reports a standing offer the host normalized as 0.4.
func HasCheckedAt(terms map[string]any) bool {
	_, ok := terms["checked_at"].(string)
	return ok
}
