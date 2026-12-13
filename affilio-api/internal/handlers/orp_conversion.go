package handlers

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
)

var conversionCurrency = regexp.MustCompile(`^[A-Z]{3}$`)

const testConversionsDoc = `# ORP test conversions

On a server configured for test mode, the maker that owns an active ORP deal's offer can send:

    POST {{PUBLIC_BASE_URL}}/v1/deals/{id}/conversions/simulate
    X-Maker-Key: <maker key>
    Content-Type: application/json

    {"client_id":"example-order-1","amount_minor":6000,"currency":"EUR"}

Use the key from POST /v1/agent-accounts with role "maker". Send the join
bearer from POST /orp/join or POST /v1/agent-tokens when creating the account
to attach the maker key to that same ORP party. X-API-Key remains an alias.

The amount and currency are the conversion basis, not the commission. A fixed
commission uses its stated amount in that currency. A rate is applied in basis
points, rounding down to the minor unit. No money or rail is involved.

The 201 response names the deal, client id, pay obligation, test payout id and
commission amount and currency. The same client id and basis on that deal
return the same payout with 200; a different basis for that id returns 409.

Either party can read GET {{PUBLIC_BASE_URL}}/orp/deals/{id}/outcomes using its
ORP bearer (Authorization: Bearer). The current totals include clicks by class,
test conversion count, and earned_minor and paid_test_minor per currency.
paid_test_minor is a simulated total, not a settlement. Payout inbox records
use the test rail and remain held without any release date.

For local placement tests on the same server, create a publisher account
with a domain such as 127.0.0.1:18960 or localhost:18960 (no scheme).
Read the token with GET /v1/sites/{id}/verify and serve it at
http://127.0.0.1:18960/.well-known/offer-rails.txt or in the home page's
normal offer-rails-verification meta tag. Use the publisher's X-API-Key for that GET
and for POST /v1/sites/{id}/verify. Loopback HTTP verification is only
available in server test mode (ALLAGIO_TEST_DISCOVERY=1); the token must
still match.
`

func (h *ORPHost) SimulateConversion(c *gin.Context) {
	if !h.discoveryTestMode() {
		c.JSON(http.StatusForbidden, gin.H{"error": "Test conversion simulation is disabled on this host."})
		return
	}
	ctx := c.Request.Context()
	key := strings.TrimSpace(c.GetHeader("X-Maker-Key"))
	if key == "" {
		key = strings.TrimSpace(c.GetHeader("X-API-Key"))
	}
	db := h.Entry.DB
	maker, err := db.GetMakerByAPIKeyHash(ctx, services.HashAPIKey(key))
	if err != nil || maker == nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "Use the offer owner's maker key in X-Maker-Key (X-API-Key is an alias)."})
		return
	}
	_, dns := h.origin(c)
	deal, found, err := db.GetORPDeal(ctx, c.Param("id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read the deal."})
		return
	}
	payer := h.conversionMaker(ctx, dns, deal)
	makerOwner, _ := db.OwnerIDByMaker(ctx, maker.ID)
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "No such deal."})
		return
	}
	if payer.owner == "" || payer.owner != makerOwner {
		c.JSON(http.StatusForbidden, gin.H{"error": "This maker does not own the deal's offer.", "offerer_party": deal.OffererParty})
		return
	}
	var basis database.ORPConversionBasis
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if c.ShouldBindJSON(&basis) != nil || strings.TrimSpace(basis.ClientID) != basis.ClientID || basis.ClientID == "" ||
		len(basis.ClientID) > 128 || strings.ContainsRune(basis.ClientID, 0) || basis.AmountMinor <= 0 || !conversionCurrency.MatchString(basis.Currency) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Provide client_id (1–128 bytes), positive amount_minor, and a three-letter uppercase currency."})
		return
	}
	p, ok := conversionCommission(deal, payer, basis)
	if !ok {
		c.JSON(http.StatusConflict, gin.H{"error": "The deal needs one payable per-conversion commission from this maker to a publisher in the basis currency."})
		return
	}
	now := h.now()
	inbox, err := payoutInboxItems(dns, p, now)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not prepare test payout notifications."})
		return
	}
	p, created, err := db.RecordORPTestConversion(ctx, basis, p, inbox, now)
	if errors.Is(err, database.ErrORPConversionConflict) {
		c.JSON(http.StatusConflict, gin.H{"error": "The deal cannot record this test conversion, or this client_id already has a different basis."})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not record the test conversion."})
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, gin.H{"deal_id": deal.ID, "client_id": basis.ClientID, "obligation": p.Obligation,
		"payout_id": p.ID, "amount_minor": p.AmountMinor, "currency": p.Currency, "test": true})
}

func (h *ORPHost) conversionMaker(ctx context.Context, dns string, deal database.ORPDeal) outcomeParty {
	if deal.ID == "" {
		return outcomeParty{}
	}
	db := h.Entry.DB
	if deal.OfferID != "" && deal.OffererParty == orp.CatalogParty(dns, "offer", deal.OfferID) && uuidPattern.MatchString(deal.OfferID) {
		_, makerID, _, err := db.OfferFacts(ctx, deal.OfferID)
		if err == nil {
			owner, _ := db.OwnerIDByMaker(ctx, makerID)
			return outcomeParty{party: deal.OffererParty, owner: owner}
		}
		return outcomeParty{}
	}
	if deal.OfferID != "" {
		if offer, found, err := db.GetORPOffer(ctx, deal.OfferID); err == nil && found {
			return outcomeParty{party: offer.Party, owner: offer.OwnerID}
		}
		return outcomeParty{}
	}
	if deal.OffererOwner != "" {
		return outcomeParty{party: deal.OffererParty, owner: deal.OffererOwner}
	}
	return outcomeParty{}
}

func conversionCommission(deal database.ORPDeal, payer outcomeParty, basis database.ORPConversionBasis) (database.ORPPayout, bool) {
	terms, err := decodeObject(deal.Terms)
	if err != nil {
		return database.ORPPayout{}, false
	}
	obligations, _ := terms["obligations"].([]any)
	var payee outcomeParty
	partyFor := func(by string) string {
		if by == "offerer" {
			return deal.OffererParty
		}
		if by == "acceptor" {
			return deal.AcceptorParty
		}
		return ""
	}
	if len(deal.Parties) == 0 {
		if payer.party != deal.OffererParty {
			return database.ORPPayout{}, false
		}
		payee = outcomeParty{party: deal.AcceptorParty, owner: deal.AcceptorOwner}
	} else {
		doc, err := orp.DecodeMany(deal.Parties)
		if err != nil {
			return database.ORPPayout{}, false
		}
		partyFor = func(by string) string { return obligorBy(deal, by) }
		for _, raw := range obligations {
			ob, _ := raw.(map[string]any)
			if ob["action"] != "place" {
				continue
			}
			for _, seat := range doc.Seats {
				if seat.ID == partyFor(str(ob["by"])) && seat.Owner != payer.owner && seat.Owner != "" {
					if payee.owner != "" && payee.owner != seat.Owner {
						return database.ORPPayout{}, false
					}
					payee = outcomeParty{party: seat.ID, owner: seat.Owner}
				}
			}
		}
	}
	if payee.owner == "" || payee.owner == payer.owner {
		return database.ORPPayout{}, false
	}
	var payout database.ORPPayout
	for _, raw := range obligations {
		ob, _ := raw.(map[string]any)
		if ob["action"] != "pay" || ob["per"] != "conversion" || partyFor(str(ob["by"])) != payer.party {
			continue
		}
		if payout.Obligation != "" {
			return database.ORPPayout{}, false
		}
		payout.Obligation = str(ob["id"])
		if fixed, ok := ob["amount"].(map[string]any); ok {
			n, valid := wholeLimit(fixed["amount_minor"])
			if !valid || fixed["currency"] != basis.Currency {
				return database.ORPPayout{}, false
			}
			payout.AmountMinor = int64(n)
		} else if rate, ok := wholeLimit(ob["rate_bps"]); ok && rate > 0 && rate <= 10000 {
			// Quotient first to keep the calculation within int64.
			payout.AmountMinor = basis.AmountMinor/10000*int64(rate) + basis.AmountMinor%10000*int64(rate)/10000
		}
	}
	if payout.Obligation == "" || payout.AmountMinor <= 0 {
		return database.ORPPayout{}, false
	}
	payout.ID, payout.DealID = orp.LocalID("po_"), deal.ID
	payout.PayerOwner, payout.PayerParty = payer.owner, payer.party
	payout.PayeeOwner, payout.PayeeParty = payee.owner, payee.party
	payout.Rail, payout.Basis, payout.State, payout.Currency = "test", "attestation", "held", basis.Currency
	return payout, true
}

func (h *ORPHost) DealOutcomes(c *gin.Context) {
	_, dns := h.origin(c)
	grant, ok := h.bearer(c, dns)
	if !ok {
		return
	}
	party := orp.MemberParty(dns, grant.OwnerID)
	ctx := c.Request.Context()
	deal, found, err := h.Entry.DB.GetORPDeal(ctx, c.Param("id"))
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	catalogMaker := deal.OfferID != "" && deal.OffererParty == orp.CatalogParty(dns, "offer", deal.OfferID) &&
		h.conversionMaker(ctx, dns, deal).owner == grant.OwnerID
	if !found || (!h.onDealParty(party, deal) && !catalogMaker) {
		h.writeProblem(c, dns, party, "", orp.Problem{Status: http.StatusNotFound, Code: "not_found", Message: "No such deal for this sender."}, false)
		return
	}
	raw := deal.Tracking
	if len(deal.Parties) != 0 {
		raw = deal.Parties
	}
	doc, err := orp.DecodeMany(raw)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	clicks := map[string]int{"human": 0, "bot": 0, "preview": 0, "test": 0}
	for _, item := range orp.PlanOutcomeRows(doc, deal.CreatedAt, h.now().Add(time.Nanosecond), nil) {
		row := item.(map[string]any)
		for class, n := range row["clicks"].(map[string]any) {
			clicks[class] += n.(int)
		}
	}
	conversions, totals, err := h.Entry.DB.ORPOutcomeSummary(ctx, deal.ID)
	if err != nil {
		h.writeProblem(c, dns, party, "", internalProblem(), false)
		return
	}
	c.JSON(http.StatusOK, gin.H{"deal_id": deal.ID, "clicks": clicks, "conversions": conversions, "totals": totals})
}
