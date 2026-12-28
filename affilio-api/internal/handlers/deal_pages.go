package handlers

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"affilio-api/internal/config"
	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/currency"
)

const (
	dealPageCommentMax  = 280
	dealPageReasonMax   = 500
	publishedDealsShown = 100
	noPublishedDeals    = "No finished deal has been published yet."
	hiddenPrice         = "Hidden by an owner"
)

// finishedDeal is the content of the public page. Both owners say yes to
// exactly this, so what changes later stays out of it (DL16, DL18).
type finishedDeal struct {
	Title       string             `json:"title"`
	Kind        string             `json:"kind"`
	Price       string             `json:"price"`
	PriceHidden bool               `json:"price_hidden"`
	FinishedAt  time.Time          `json:"finished_at"`
	Sides       []finishedSide     `json:"sides"`
	Proof       []finishedProof    `json:"proof"`
	Mentions    []publishedMention `json:"mentions,omitempty"`
}

type finishedSide struct {
	Name    string   `json:"name"`
	Website string   `json:"website"`
	Gave    []string `json:"gave"`
	Comment string   `json:"comment,omitempty"`
}

type finishedProof struct {
	At   *time.Time `json:"at,omitempty"`
	Text string     `json:"text"`
	URL  string     `json:"url,omitempty"`
}

// publishedMention is a mention whose page Allagio keeps opening.
type publishedMention struct {
	Obligation string `json:"obligation"`
	URL        string `json:"url"`
	Label      string `json:"label,omitempty"`
}

// mentionLook is what Allagio saw the last time it opened a mention.
type mentionLook struct {
	Obligation string     `json:"obligation"`
	There      bool       `json:"there"`
	At         *time.Time `json:"at,omitempty"`
	Text       string     `json:"text"`
}

type publishedDeal struct {
	finishedDeal
	Slug        string        `json:"slug"`
	URL         string        `json:"url"`
	PublishedAt time.Time     `json:"published_at"`
	LastLooks   []mentionLook `json:"last_looks,omitempty"`
}

func (d finishedDeal) Names() string { return d.Sides[0].Name + " and " + d.Sides[1].Name }

func (d finishedDeal) hash() (string, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	content, err := decodeObject(raw)
	return orp.ContentHash(content), err
}

var placeNouns = map[string]string{
	"web.article": "an article", "web.page": "a web page", "newsletter.issue": "a newsletter issue",
	"newsletter.dedicated": "a newsletter of its own", "social.post": "a social post", "social.reply": "a social reply",
	"social.profile": "a social profile", "video.description": "a video description", "video.segment": "a video",
	"audio.segment": "a podcast", "audio.notes": "podcast notes", "community.post": "a community post", orp.SlotKind: "a spot in an app",
}

func placeKind(obligation map[string]any) string {
	space, _ := obligation["space"].(map[string]any)
	kinds, _ := space["kinds"].([]any)
	for _, kind := range kinds {
		if placeNouns[str(kind)] != "" {
			return str(kind)
		}
	}
	return ""
}

func inPlace(obligation map[string]any) string {
	if noun := placeNouns[placeKind(obligation)]; noun != "" {
		return " in " + noun
	}
	return ""
}

// workName names the work of an obligation other than a payment. It never uses
// words that an agent wrote, which can hold a price or an address.
func workName(obligation map[string]any) string {
	switch obligation["action"] {
	case "place":
		what := "a mention"
		if count, _ := obligation["count"].(float64); count > 1 {
			what = strconv.Itoa(int(count)) + " mentions"
		} else if placeKind(obligation) == orp.SlotKind {
			what = "a card"
		}
		return what + inPlace(obligation)
	case "repost":
		return "a repost"
	case "comment":
		return "a comment"
	case "credit":
		return "credits"
	case "share":
		return "shared totals, never personal data"
	}
	return "the work they agreed to"
}

func workGiven(obligation map[string]any, label string) string {
	given := atStart(workName(obligation))
	if obligation["action"] == "place" {
		content, _ := obligation["content"].(map[string]any)
		if str(obligation["destination"]) != "" || content["link"] == true || content["direct"] == true {
			given += " with a link"
		}
		if label != "" {
			given += ", marked “" + label + "”"
		}
	}
	return given + "."
}

func atStart(text string) string { return strings.ToUpper(text[:1]) + text[1:] }

var currencySigns = map[string]string{"USD": "$", "EUR": "€", "GBP": "£"}

func priceText(minor int64, code string) string {
	digits := 2
	if unit, err := currency.ParseISO(code); err == nil {
		digits, _ = currency.Standard.Rounding(unit)
	}
	value := float64(minor) / math.Pow10(digits)
	if value == math.Trunc(value) {
		digits = 0
	}
	text := strconv.FormatFloat(value, 'f', digits, 64)
	if sign := currencySigns[code]; sign != "" {
		return sign + text
	}
	return text + " " + code
}

func pricesText(amounts map[string]int64) string {
	var prices []string
	for _, code := range slices.Sorted(maps.Keys(amounts)) {
		prices = append(prices, priceText(amounts[code], code))
	}
	return strings.Join(prices, " and ")
}

var errNotFinished = errors.New("the deal cannot have a public page")

// finishedFacts is what the record says about a finished deal, before the
// owners' own words.
type finishedFacts struct {
	owners   [2]string
	deal     finishedDeal
	paid     [2]map[string]int64
	payments []finishedPayment
	finished bool
}

type finishedPayment struct {
	payee int
	at    time.Time
}

// finishedFacts reads the record of a deal. It answers errNotFinished, with the
// owners alone, when the deal may not have a public page (DL14).
func (h *HostedHandler) finishedFacts(ctx context.Context, deal database.ORPDeal) (finishedFacts, error) {
	facts := finishedFacts{paid: [2]map[string]int64{{}, {}}}
	parties := dealCounterparties(deal, "")
	if len(parties) != 2 {
		return facts, errNotFinished
	}
	for i, party := range parties {
		facts.owners[i] = h.Deals.ownerOf(deal, party)
	}
	facts.deal.Sides = make([]finishedSide, 2)
	if slices.Contains(facts.owners[:], "") {
		return facts, errNotFinished
	}
	if deal.State != "active" && deal.State != "completed" {
		return facts, errNotFinished
	}
	counts, err := h.DB.CountsInPublic(ctx, deal.ID)
	if err != nil {
		return facts, err
	}
	disputes, err := h.DB.ORPDisputes(ctx, deal.ID)
	if err != nil {
		return facts, err
	}
	if !counts || slices.ContainsFunc(disputes, func(d database.ORPDispute) bool { return d.EndedAt == nil }) {
		return facts, errNotFinished
	}
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		return facts, err
	}
	var rows []map[string]any
	if err := json.Unmarshal(deal.Obligations, &rows); err != nil {
		return facts, err
	}
	proofs, err := h.DB.FirstProofs(ctx, deal.ID)
	if err != nil {
		return facts, err
	}
	payouts, err := h.DB.ListORPDealPayouts(ctx, deal.ID)
	if err != nil {
		return facts, err
	}
	payouts = slices.DeleteFunc(payouts, func(p database.ORPPayout) bool { return p.State == "reversed" || p.State == "failed" })

	facts.deal.Proof = []finishedProof{{At: agreedAt(deal.Bound), Text: "Both sides agreed to the deal."}}
	label := orp.DisclosureLabel(terms)
	work, places := [2][]string{}, 0
	raw, _ := terms["obligations"].([]any)
	obligations := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		obligation, _ := item.(map[string]any)
		obligations = append(obligations, obligation)
	}
	for _, planned := range orp.PlanPayouts(obligations, obligationStates(rows), deal.OffererParty, deal.AcceptorParty) {
		if !slices.ContainsFunc(payouts, func(p database.ORPPayout) bool {
			return p.Obligation == planned.Obligation && p.BasisObligation == planned.BasisObligation
		}) {
			return facts, errNotFinished
		}
	}
	for _, obligation := range obligations {
		id := str(obligation["id"])
		obligor, _ := database.ObligationObligor(deal, id)
		by := slices.Index(parties, obligor)
		if by < 0 {
			return facts, errNotFinished
		}
		if obligation["action"] == "pay" {
			if !slices.ContainsFunc(payouts, func(p database.ORPPayout) bool { return p.Obligation == id }) {
				return facts, errNotFinished
			}
			continue
		}
		row := rowOf(rows, id)
		if row["state"] != "verified" || row["unsettled"] == true || row["test_fixture"] == true {
			return facts, errNotFinished
		}
		work[by] = append(work[by], workName(obligation))
		if obligation["action"] == "place" {
			places++
		}
		side := &facts.deal.Sides[by]
		side.Gave = append(side.Gave, workGiven(obligation, label))
		facts.addWork(obligation, row, label, proofs[id])
	}
	for _, p := range payouts {
		payer := slices.Index(facts.owners[:], p.PayerOwner)
		if p.State != "paid" || p.AnsweredAt == nil || p.Rail == "test" || payer < 0 {
			return facts, errNotFinished
		}
		facts.paid[payer][p.Currency] += p.AmountMinor
		facts.payments = append(facts.payments, finishedPayment{payee: 1 - payer, at: p.AnsweredAt.UTC()})
	}
	names := make([]string, 0, len(work))
	for _, given := range work {
		if len(given) > 0 {
			names = append(names, strings.Join(given, " and "))
		}
	}
	if len(names) == 0 {
		return facts, errNotFinished
	}
	facts.finished = true
	facts.deal.Title = atStart(strings.Join(names, " for "))
	switch {
	case len(payouts) > 0 && places > 0:
		facts.deal.Kind = "Paid mention"
	case len(payouts) > 0:
		facts.deal.Kind = "Paid work"
	case len(names) == 2:
		facts.deal.Kind = "Swap"
	case places > 0:
		facts.deal.Kind = "Free mention"
	default:
		facts.deal.Kind = "Free work"
	}
	return facts, nil
}

func (f *finishedFacts) addWork(obligation, row map[string]any, label string, proved time.Time) {
	address := str(row["url"])
	proof := finishedProof{Text: "Allagio checked the work and found what was agreed.", URL: address}
	if at := readStamp(row["at"]); proved.IsZero() && at != nil {
		proved = *at
	}
	if !proved.IsZero() {
		at := proved.UTC()
		proof.At = &at
	}
	switch {
	case row["method"] == "attestation":
		proof.Text, proof.URL = "The other side confirmed the mention"+inPlace(obligation)+". Allagio could not open it.", ""
		if obligation["action"] != "place" {
			proof.Text = "The other side confirmed the work. Allagio could not check it."
		}
	case placeKind(obligation) == orp.SlotKind:
		proof.Text, proof.URL = "The app showed the card, and Allagio recorded it.", ""
	case obligation["action"] == "place" && row["method"] != "proof_url" && row["method"] != "platform_check":
		proof.Text, proof.URL = "People reached the page through the tracked link.", ""
	case obligation["action"] == "place" && address != "":
		proof.Text = "Allagio opened the page and found the mention."
		f.deal.Mentions = append(f.deal.Mentions, publishedMention{
			Obligation: str(obligation["id"]), URL: address, Label: label,
		})
	}
	f.deal.Proof = append(f.deal.Proof, proof)
}

// page puts the owners' own words on the facts.
func (f finishedFacts) page(p database.DealPage) finishedDeal {
	deal := f.deal
	deal.Sides = slices.Clone(f.deal.Sides)
	deal.Proof = slices.Clone(f.deal.Proof)
	total := map[string]int64{}
	for i, owner := range f.owners {
		own := p.Side(owner)
		side := &deal.Sides[i]
		side.Name, side.Website, side.Comment = own.Name, own.Website, own.Comment
		deal.PriceHidden = deal.PriceHidden || own.HidePrice
		for code, amount := range f.paid[i] {
			total[code] += amount
		}
	}
	deal.PriceHidden = deal.PriceHidden && len(total) > 0
	switch {
	case len(total) == 0:
		deal.Price = "No money"
	case deal.PriceHidden:
		deal.Price = hiddenPrice
	default:
		deal.Price = pricesText(total)
	}
	for i := range f.owners {
		if len(f.paid[i]) == 0 {
			continue
		}
		gave := pricesText(f.paid[i]) + ", paid straight to the other side."
		if deal.PriceHidden {
			gave = "A payment straight to the other side. The amount is hidden."
		}
		deal.Sides[i].Gave = append(slices.Clone(deal.Sides[i].Gave), gave)
	}
	for _, payment := range f.payments {
		deal.Proof = append(deal.Proof, finishedProof{At: &payment.at, Text: cmp.Or(deal.Sides[payment.payee].Name, "The other side") + " confirmed that the money arrived."})
	}
	if len(total) == 0 {
		deal.Proof = append(deal.Proof, finishedProof{Text: "No money was part of this deal."})
	}
	for _, proof := range deal.Proof {
		if proof.At != nil && proof.At.After(deal.FinishedAt) {
			deal.FinishedAt = *proof.At
		}
	}
	return deal
}

func rowOf(rows []map[string]any, id string) map[string]any {
	if i := slices.IndexFunc(rows, func(row map[string]any) bool { return row["id"] == id }); i >= 0 {
		return rows[i]
	}
	return nil
}

func readStamp(value any) *time.Time {
	at, err := time.Parse(time.RFC3339, str(value))
	if err != nil {
		return nil
	}
	at = at.UTC()
	return &at
}

// agreedAt is when the second side agreed.
func agreedAt(bound json.RawMessage) *time.Time {
	var rows []map[string]any
	_ = json.Unmarshal(bound, &rows)
	var last *time.Time
	for _, row := range rows {
		if at := readStamp(row["at"]); at != nil && (last == nil || at.After(*last)) {
			last = at
		}
	}
	return last
}

// dealPageView is what one owner sees while they decide about the page.
type dealPageView struct {
	State       string         `json:"state"`
	Page        *finishedDeal  `json:"page,omitempty"`
	PageHash    string         `json:"page_hash,omitempty"`
	Yours       *ownDealPage   `json:"yours,omitempty"`
	You         int            `json:"you"`
	Finished    bool           `json:"finished"`
	Paid        [2]string      `json:"paid"`
	Payees      []int          `json:"payees"`
	TheyHide    bool           `json:"they_hide_price"`
	YourYesAt   *time.Time     `json:"your_yes_at,omitempty"`
	TheirYesAt  *time.Time     `json:"their_yes_at,omitempty"`
	Refusal     string         `json:"refusal,omitempty"`
	URL         string         `json:"url,omitempty"`
	PublishedAt *time.Time     `json:"published_at,omitempty"`
	TakenDown   *dealPageTaken `json:"taken_down,omitempty"`
}

type ownDealPage struct {
	Name      string `json:"name"`
	Website   string `json:"website"`
	Comment   string `json:"comment"`
	HidePrice bool   `json:"hide_price"`
}

type dealPageTaken struct {
	At    time.Time `json:"at"`
	ByYou bool      `json:"by_you"`
}

func (h *HostedHandler) dealPageURL(slug string) string {
	return config.DocumentOrigin(h.BaseURL) + "/deals/" + slug
}

// shownPage is the public page as it stands, or the page that would go up now.
func shownPage(p database.DealPage, facts finishedFacts) (finishedDeal, string, error) {
	if p.Live() {
		var page finishedDeal
		err := json.Unmarshal(p.Page, &page)
		return page, p.ConfirmedHash, err
	}
	page := facts.page(p)
	hash, err := page.hash()
	return page, hash, err
}

func (h *HostedHandler) viewDealPage(p database.DealPage, facts finishedFacts, ownerID string) (dealPageView, error) {
	page, hash, err := shownPage(p, facts)
	if err != nil {
		return dealPageView{}, err
	}
	you := slices.Index(facts.owners[:], ownerID)
	if you < 0 {
		return dealPageView{}, fmt.Errorf("owner %s is not on deal %s", ownerID, p.DealID)
	}
	own, other := p.Side(ownerID), p.Side(facts.owners[1-you])
	view := dealPageView{
		State: "form", Page: &page, PageHash: hash, You: you, Refusal: p.Refusal,
		Finished: facts.finished, Paid: [2]string{pricesText(facts.paid[0]), pricesText(facts.paid[1])}, TheyHide: other.HidePrice, Payees: []int{},
		Yours: &ownDealPage{Name: own.Name, Website: own.Website, Comment: own.Comment, HidePrice: own.HidePrice},
	}
	for _, payment := range facts.payments {
		view.Payees = append(view.Payees, payment.payee)
	}
	if own.YesHash == hash {
		view.YourYesAt = own.YesAt
	}
	if other.YesHash == hash {
		view.TheirYesAt = other.YesAt
	}
	switch {
	case p.Live():
		view.State, view.URL, view.PublishedAt = "live", h.dealPageURL(p.Slug), p.PublishedAt
	case view.YourYesAt != nil:
		view.State = "waiting"
	case own.YesAt != nil:
		view.State = "changed"
	case p.TakenDownAt != nil:
		view.State = "down"
		view.TakenDown = &dealPageTaken{At: *p.TakenDownAt, ByYou: p.TakenDownBy == ownerID}
	}
	return view, nil
}

func writeNotFinished(c *gin.Context, dealID string, err error) {
	if errors.Is(err, errNotFinished) {
		c.JSON(http.StatusConflict, gin.H{"reason": "not_finished", "error": "This deal can't have a public page now. It has to be done and paid on both sides, with no open dispute, and it can't be a test."})
		return
	}
	log.Printf("deal page %s: %v", dealID, err)
	c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
}

func (h *HostedHandler) writeDealPage(c *gin.Context, p database.DealPage, facts finishedFacts) {
	view, err := h.viewDealPage(p, facts, ownerFrom(c).ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	c.JSON(http.StatusOK, view)
}

// ownerDealPage shows a page that is up, or was taken down, whatever became of
// the deal since, so that its owner can always take it down and see that it is.
func (h *HostedHandler) ownerDealPage(c *gin.Context) {
	deal, ok := h.dealOfAccount(c)
	if !ok {
		return
	}
	page, err := h.DB.DealPage(c.Request.Context(), deal.ID)
	if err != nil {
		writeNotFinished(c, deal.ID, err)
		return
	}
	facts, err := h.finishedFacts(c.Request.Context(), deal)
	if err != nil && !((page.Live() || page.TakenDownAt != nil) && errors.Is(err, errNotFinished)) {
		writeNotFinished(c, deal.ID, err)
		return
	}
	h.writeDealPage(c, page, facts)
}

// dealPageNews is what the deal itself says about its public page.
type dealPageNews struct {
	State       string `json:"state"`
	TheySaidYes bool   `json:"they_said_yes"`
}

func (h *HostedHandler) dealPageNews(ctx context.Context, deal database.ORPDeal, ownerID string) (*dealPageNews, error) {
	page, err := h.DB.DealPage(ctx, deal.ID)
	if err != nil {
		return nil, err
	}
	facts, err := h.finishedFacts(ctx, deal)
	if errors.Is(err, errNotFinished) && !page.Live() {
		return nil, nil
	}
	if err != nil && !errors.Is(err, errNotFinished) {
		return nil, err
	}
	view, err := h.viewDealPage(page, facts, ownerID)
	return &dealPageNews{State: view.State, TheySaidYes: view.TheirYesAt != nil}, err
}

func (own *ownDealPage) tidy() *orp.Problem {
	invalid := func(err error, field string) *orp.Problem {
		problem := orp.Invalid(err.Error(), field)
		return &problem
	}
	if err := publicLine(&own.Name, "name", directoryNameMax); err != nil {
		return invalid(err, "/name")
	}
	website, err := publicWebsite(own.Website)
	if err != nil {
		return invalid(err, "/website")
	}
	own.Website = website
	if strings.TrimSpace(own.Comment) == "" {
		own.Comment = ""
		return nil
	}
	if err := publicLine(&own.Comment, "comment", dealPageCommentMax); err != nil {
		return invalid(err, "/comment")
	}
	return nil
}

// clearAnswers takes the page down and forgets every answer about it (DL16).
func clearAnswers(p *database.DealPage) {
	for i := range p.Sides {
		p.Sides[i].YesHash = ""
	}
	p.Page, p.PublishedAt, p.ConfirmedHash, p.ConfirmedAt = nil, nil, "", nil
}

// publish puts the page up once both owners and a person at Allagio agreed to
// the same content.
func publish(p *database.DealPage, page finishedDeal, hash string, now time.Time) error {
	if p.PublishedAt != nil || p.ConfirmedHash != hash || !p.AgreedOn(hash) {
		return nil
	}
	raw, err := json.Marshal(page)
	if err != nil {
		return err
	}
	p.Page, p.PublishedAt, p.Names = raw, &now, page.Names()
	return nil
}

var errPageChanged = errors.New("the page changed")

// sayYesToDealPage stores the owner's part of the page and their yes to the whole of it.
// The hash names the page they read.
func (h *HostedHandler) sayYesToDealPage(c *gin.Context) {
	var body struct {
		ownDealPage
		PageHash string `json:"page_hash"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.PageHash == "" {
		writeOwnerProblem(c, orp.Invalid("Send your part and the page_hash of the page you read.", "/page_hash"))
		return
	}
	if problem := body.tidy(); problem != nil {
		writeOwnerProblem(c, *problem)
		return
	}
	deal, ok := h.dealOfAccount(c)
	if !ok {
		return
	}
	facts, err := h.finishedFacts(c.Request.Context(), deal)
	if err != nil {
		writeNotFinished(c, deal.ID, err)
		return
	}
	ownerID, now := ownerFrom(c).ID, time.Now().UTC()
	wentLive, asked := false, false
	page, err := h.DB.ChangeDealPage(c.Request.Context(), deal.ID, func(p *database.DealPage) error {
		read, err := h.viewDealPage(*p, facts, ownerID)
		if err != nil {
			return err
		}
		if read.PageHash != body.PageHash {
			return errPageChanged
		}
		wasLive := p.Live()
		own := p.Side(ownerID)
		own.Name, own.Website, own.Comment, own.HidePrice = body.Name, body.Website, body.Comment, body.HidePrice
		p.SetSide(own)
		content := facts.page(*p)
		hash, err := content.hash()
		if err != nil {
			return err
		}
		if hash != body.PageHash {
			clearAnswers(p)
		}
		own.YesHash, own.YesAt = hash, &now
		p.SetSide(own)
		p.TakenDownAt, p.TakenDownBy, p.Refusal = nil, "", ""
		if err := publish(p, content, hash, now); err != nil {
			return err
		}
		wentLive = p.Live() && !wasLive
		asked = !p.AgreedOn(hash)
		return nil
	})
	if errors.Is(err, errPageChanged) {
		writeOwnerProblem(c, orp.Problem{Status: http.StatusConflict, Message: "The page changed while you were reading it. Read it again."})
		return
	}
	if err != nil {
		log.Printf("deal page %s: %v", deal.ID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	switch {
	case wentLive:
		h.tellDealPageLive(c.Request.Context(), page, facts)
	case asked:
		h.tellDealPage(c.Request.Context(), deal.ID, otherOwner(facts, ownerID), "asked",
			body.Name+" would like to show your finished deal “"+facts.deal.Title+"” on a public page. Read the page and decide.")
	case page.PublishedAt == nil && h.OperatorID != "":
		h.Deals.notifyOwner(c.Request.Context(), h.OperatorID, map[string]any{"type": "deal.page", "deal": deal.ID, "event": "to_confirm"},
			"Two owners agreed to show a finished deal. A person at Allagio has to confirm that it is real: "+deal.ID)
	}
	h.writeDealPage(c, page, facts)
}

func otherOwner(facts finishedFacts, ownerID string) string {
	return facts.owners[1-slices.Index(facts.owners[:], ownerID)]
}

func (h *HostedHandler) tellDealPage(ctx context.Context, dealID, ownerID, event, text string) {
	h.Deals.notifyOwner(ctx, ownerID, map[string]any{"type": "deal.page", "deal": dealID, "event": event},
		text+" See "+strings.TrimRight(h.BaseURL, "/")+"/owner/deals/"+dealID+"/page")
}

func (h *HostedHandler) tellDealPageLive(ctx context.Context, page database.DealPage, facts finishedFacts) {
	for _, owner := range facts.owners {
		h.tellDealPage(ctx, page.DealID, owner, "published", "Your finished deal is public at "+h.dealPageURL(page.Slug)+". You can take it down at any time.")
	}
}

// withdrawDealPage takes a yes back. A public page goes down for both, and
// returns only after a new yes from both (DL19). It works whatever became of
// the deal since.
func (h *HostedHandler) withdrawDealPage(c *gin.Context) {
	deal, ok := h.dealOfAccount(c)
	if !ok {
		return
	}
	ownerID, now := ownerFrom(c).ID, time.Now().UTC()
	wasLive := false
	page, err := h.DB.ChangeDealPage(c.Request.Context(), deal.ID, func(p *database.DealPage) error {
		wasLive = p.Live()
		for i := range p.Sides {
			if wasLive || p.Sides[i].OwnerID == ownerID {
				p.Sides[i].YesHash, p.Sides[i].YesAt = "", nil
			}
		}
		if wasLive {
			p.Page, p.PublishedAt, p.TakenDownAt, p.TakenDownBy = nil, nil, &now, ownerID
		}
		return nil
	})
	if err != nil {
		log.Printf("deal page %s: %v", deal.ID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"reason": "unavailable"})
		return
	}
	if wasLive {
		for _, side := range page.Sides {
			if side.OwnerID != ownerID {
				h.tellDealPage(c.Request.Context(), deal.ID, side.OwnerID, "taken_down",
					"The other owner took down the public page of your finished deal. The deal and its payments stay as they are.")
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"withdrawn": true})
}

// DealPagesToConfirm is the operator's list of pages that wait for a person at
// Allagio (DL15).
func (h *HostedHandler) DealPagesToConfirm(c *gin.Context) {
	ctx := c.Request.Context()
	ids, err := h.DB.DealPagesToConfirm(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unavailable"})
		return
	}
	pages := make([]gin.H, 0, len(ids))
	for _, id := range ids {
		item, err := h.dealPageToConfirm(ctx, id)
		if err != nil {
			log.Printf("deal page %s: %v", id, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "unavailable"})
			return
		}
		if item != nil {
			pages = append(pages, item)
		}
	}
	c.JSON(http.StatusOK, gin.H{"pages": pages})
}

func (h *HostedHandler) dealPageToConfirm(ctx context.Context, dealID string) (gin.H, error) {
	deal, found, err := h.DB.GetORPDeal(ctx, dealID)
	if err != nil || !found {
		return nil, err
	}
	facts, err := h.finishedFacts(ctx, deal)
	if errors.Is(err, errNotFinished) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	stored, err := h.DB.DealPage(ctx, dealID)
	if err != nil {
		return nil, err
	}
	page := facts.page(stored)
	hash, err := page.hash()
	if err != nil || !stored.AgreedOn(hash) {
		return nil, err
	}
	owners := make([]gin.H, 0, len(facts.owners))
	for _, owner := range facts.owners {
		email, err := h.DB.OwnerEmail(ctx, owner)
		if err != nil {
			return nil, err
		}
		owners = append(owners, gin.H{"owner_id": owner, "email": email, "name": stored.Side(owner).Name})
	}
	return gin.H{"deal": dealID, "page": page, "page_hash": hash, "owners": owners}, nil
}

// AnswerDealPage stores what a person at Allagio decided: the deal is real, its
// owners are two people and neither is part of Allagio, or not.
func (h *HostedHandler) AnswerDealPage(c *gin.Context) {
	var body struct {
		PageHash string `json:"page_hash"`
		Real     *bool  `json:"real"`
		Reason   string `json:"reason"`
	}
	err := c.ShouldBindJSON(&body)
	body.Reason = strings.TrimSpace(body.Reason)
	if err != nil || body.Real == nil || body.PageHash == "" || !*body.Real && body.Reason == "" || len([]rune(body.Reason)) > dealPageReasonMax {
		c.JSON(http.StatusBadRequest, gin.H{"error": "give page_hash, real as true or false, and for a no the reason in at most 500 characters"})
		return
	}
	ctx := c.Request.Context()
	deal, found, err := h.DB.GetORPDeal(ctx, c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unavailable"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "no such deal"})
		return
	}
	facts, err := h.finishedFacts(ctx, deal)
	if errors.Is(err, errNotFinished) {
		c.JSON(http.StatusConflict, gin.H{"error": errNotFinished.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unavailable"})
		return
	}
	now := time.Now().UTC()
	page, err := h.DB.ChangeDealPage(ctx, deal.ID, func(p *database.DealPage) error {
		content := facts.page(*p)
		hash, err := content.hash()
		if err != nil {
			return err
		}
		if hash != body.PageHash || !p.AgreedOn(hash) {
			return errPageChanged
		}
		if !*body.Real {
			clearAnswers(p)
			for i := range p.Sides {
				p.Sides[i].YesAt = nil
			}
			p.Refusal = body.Reason
			return nil
		}
		p.ConfirmedHash, p.ConfirmedAt = hash, &now
		return publish(p, content, hash, now)
	})
	if errors.Is(err, errPageChanged) {
		c.JSON(http.StatusConflict, gin.H{"error": "the page changed, or an owner took their yes back"})
		return
	}
	if err != nil {
		log.Printf("deal page %s: %v", deal.ID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unavailable"})
		return
	}
	if !page.Live() {
		for _, owner := range facts.owners {
			h.tellDealPage(ctx, deal.ID, owner, "refused", "Allagio could not confirm the public page of your finished deal, so it stays private. "+body.Reason)
		}
		c.JSON(http.StatusOK, gin.H{"published": false})
		return
	}
	h.tellDealPageLive(ctx, page, facts)
	c.JSON(http.StatusOK, gin.H{"published": true, "url": h.dealPageURL(page.Slug)})
}

func (h *HostedHandler) viewPublishedDeal(stored database.PublishedDeal) (publishedDeal, error) {
	view := publishedDeal{Slug: stored.Slug, URL: h.dealPageURL(stored.Slug), PublishedAt: stored.PublishedAt.UTC()}
	if err := json.Unmarshal(stored.Page, &view.finishedDeal); err != nil {
		return view, err
	}
	if len(view.Sides) != 2 {
		return view, fmt.Errorf("published deal %s has %d sides", stored.Slug, len(view.Sides))
	}
	confirmed := stored.ConfirmedAt.UTC()
	view.Proof = append(view.Proof, finishedProof{
		At:   &confirmed,
		Text: "A person at Allagio confirmed that the deal is real and that two different people own the two sides. Neither is part of Allagio.",
	})
	var rows []map[string]any
	if err := json.Unmarshal(stored.Obligations, &rows); err != nil {
		return view, err
	}
	for _, mention := range view.Mentions {
		view.LastLooks = append(view.LastLooks, lastLook(mention, rowOf(rows, mention.Obligation), time.Now()))
	}
	return view, nil
}

func lastLook(mention publishedMention, row map[string]any, now time.Time) mentionLook {
	gone := cmp.Or(str(row["removed_at"]), str(row["gone_since"]))
	look := mentionLook{Obligation: mention.Obligation, There: row["state"] == "verified" && gone == "", At: readStamp(row["verified_at"])}
	if !look.There {
		look.At = readStamp(gone)
		look.Text = "Last look: the mention is no longer there."
		return look
	}
	look.Text = "Last look: the mention is still there."
	if until := readStamp(row["keep_until"]); until != nil {
		verb := "It stays up until at least "
		if until.Before(now) {
			verb = "It had to stay up until "
		}
		look.Text += " " + verb + day(*until) + "."
	}
	return look
}

func (h *HostedHandler) publishedDeals(ctx context.Context) ([]publishedDeal, int, error) {
	if h.DB == nil || h.DB.Pool == nil {
		return nil, 0, errors.New("no database")
	}
	stored, total, err := h.DB.PublishedDeals(ctx, publishedDealsShown)
	if err != nil {
		return nil, 0, err
	}
	deals := make([]publishedDeal, 0, len(stored))
	for _, one := range stored {
		view, err := h.viewPublishedDeal(one)
		if err != nil {
			return nil, 0, err
		}
		deals = append(deals, view)
	}
	return deals, total, nil
}

func (h *HostedHandler) publishedDealBySlug(ctx context.Context, slug string) (publishedDeal, error) {
	if h.DB == nil || h.DB.Pool == nil {
		return publishedDeal{}, errors.New("no database")
	}
	stored, err := h.DB.PublishedDeal(ctx, slug)
	if err != nil {
		return publishedDeal{}, err
	}
	return h.viewPublishedDeal(stored)
}

// PublishedDeals is GET /v1/deals/finished: every deal whose two owners chose
// to show it (DL20).
func (h *HostedHandler) PublishedDeals(c *gin.Context) {
	deals, total, err := h.publishedDeals(c.Request.Context())
	if err != nil {
		log.Printf("published deals: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "finished deals unavailable"})
		return
	}
	answer := gin.H{"deals": deals, "total": total}
	if total == 0 {
		answer["message"] = noPublishedDeals
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, answer)
}

// PublishedDeal is GET /v1/deals/finished/:slug. An address whose page was
// taken down answers like one that never had a page (DL19).
func (h *HostedHandler) PublishedDeal(c *gin.Context) {
	deal, err := h.publishedDealBySlug(c.Request.Context(), c.Param("slug"))
	c.Header("Cache-Control", "no-store")
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	case err != nil:
		log.Printf("published deal: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "finished deals unavailable"})
	default:
		c.JSON(http.StatusOK, deal)
	}
}

func (h *HostedHandler) dealsPage(c *gin.Context) {
	deals, _, err := h.publishedDeals(c.Request.Context())
	status, view := http.StatusOK, h.landingView()
	if err != nil {
		log.Printf("published deals: %v", err)
		status = http.StatusServiceUnavailable
	}
	view["Deals"], view["Unread"] = deals, err != nil
	h.writeBuiltPage(c, status, "deals", view)
}

func (h *HostedHandler) dealsMarkdown(c *gin.Context) {
	deals, _, err := h.publishedDeals(c.Request.Context())
	if err != nil {
		log.Printf("published deals: %v", err)
		writeMethodBody(c, http.StatusServiceUnavailable, "text/markdown; charset=utf-8", []byte("finished deals unavailable\n"))
		return
	}
	var b strings.Builder
	b.WriteString("# Finished deals on Allagio\n\n")
	if len(deals) == 0 {
		b.WriteString(noPublishedDeals + " When a deal is done and both owners want to show it, it gets its own page here. This list never holds an example or a test.\n")
	}
	for _, deal := range deals {
		fmt.Fprintf(&b, "- [%s](%s.md): %s. %s. Price: %s. Finished on %s.\n", markdownText(deal.Names()), deal.URL, markdownText(deal.Title), deal.Kind, deal.Price, day(deal.FinishedAt))
	}
	writeMethodBody(c, http.StatusOK, "text/markdown; charset=utf-8", []byte(b.String()))
}

func (h *HostedHandler) dealPage(c *gin.Context) {
	slug, plain := strings.CutSuffix(c.Param("slug"), ".md")
	deal, err := h.publishedDealBySlug(c.Request.Context(), slug)
	status, view := http.StatusOK, h.landingView()
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		status = http.StatusNotFound
	case err != nil:
		log.Printf("published deal: %v", err)
		status = http.StatusServiceUnavailable
	default:
		view["Deal"] = deal
	}
	if !plain {
		h.writeBuiltPage(c, status, "deal", view)
		return
	}
	body := "not found\n"
	switch status {
	case http.StatusOK:
		body = deal.markdown()
	case http.StatusServiceUnavailable:
		body = "finished deals unavailable\n"
	}
	writeMethodBody(c, status, "text/markdown; charset=utf-8", []byte(body))
}

var markdownMarks = strings.NewReplacer(`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "<", `\<`, ">", `\>`, "#", `\#`, "|", `\|`)

func markdownText(text string) string { return markdownMarks.Replace(text) }

func (d publishedDeal) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\n- Finished: %s\n- Kind of deal: %s\n- Price: %s\n- Address: %s\n\n## Who gave what\n",
		markdownText(d.Names()), markdownText(d.Title), day(d.FinishedAt), d.Kind, d.Price, d.URL)
	for _, side := range d.Sides {
		fmt.Fprintf(&b, "\n### %s\n\n<%s>\n\n", markdownText(side.Name), side.Website)
		for _, gave := range side.Gave {
			fmt.Fprintf(&b, "- %s\n", markdownText(gave))
		}
		if side.Comment != "" {
			fmt.Fprintf(&b, "\nIn their own words: “%s”\n", markdownText(side.Comment))
		}
	}
	b.WriteString("\n## How we know\n\n")
	for _, proof := range d.Proof {
		b.WriteString("- ")
		if proof.At != nil {
			b.WriteString(day(*proof.At) + ": ")
		}
		b.WriteString(markdownText(proof.Text))
		if proof.URL != "" {
			b.WriteString(" <" + proof.URL + ">")
		}
		b.WriteString("\n")
	}
	for _, look := range d.LastLooks {
		b.WriteString("- ")
		if look.At != nil {
			b.WriteString(day(*look.At) + ": ")
		}
		b.WriteString(look.Text + "\n")
	}
	b.WriteString("\nBoth owners read this page and said yes to it. Either can take it down at any time.\n")
	return b.String()
}
