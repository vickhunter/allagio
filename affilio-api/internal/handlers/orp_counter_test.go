package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
)

func counterTerms() map[string]any {
	terms := testTerms()
	terms["title"] = "countered"
	return terms
}

func counterDeal(t *testing.T, r http.Handler, makerToken, maker, publisher string) (dealID, termsHash string) {
	t.Helper()
	offer := orpEnvelope("offer", "m_ctr_offer", maker, map[string]any{"terms": testTerms()})
	offer["to"] = publisher
	rec, body := postJSON(t, r, http.MethodPost, "/orp", offer, bearerHeader(makerToken))
	inner, _ := body["body"].(map[string]any)
	if rec.Code != http.StatusOK || inner["state"] != "proposed" {
		t.Fatalf("offer %d %s", rec.Code, rec.Body.String())
	}
	dealID, _ = body["deal"].(string)
	termsHash, _ = inner["terms_hash"].(string)
	return dealID, termsHash
}

func sendCounter(t *testing.T, r http.Handler, token, from, dealID, suffix string, terms map[string]any) (int, map[string]any) {
	t.Helper()
	msg := orpEnvelope("counter", "m_ctr_"+suffix, from, map[string]any{"terms": terms})
	msg["deal"] = dealID
	rec, body := postJSON(t, r, http.MethodPost, "/orp", msg, bearerHeader(token))
	return rec.Code, body
}

func acceptDealWith(t *testing.T, r http.Handler, token, from, dealID, termsHash, suffix string) (int, map[string]any) {
	t.Helper()
	msg := orpEnvelope("accept", "m_acc_"+suffix, from, map[string]any{"terms_hash": termsHash})
	msg["deal"] = dealID
	rec, body := postJSON(t, r, http.MethodPost, "/orp", msg, bearerHeader(token))
	return rec.Code, body
}

func dealRow(t *testing.T, db *database.DB, dealID string) (state, termsHash string, waiting map[string]any) {
	t.Helper()
	var raw []byte
	err := db.Pool.QueryRow(context.Background(), `SELECT state, terms_hash, COALESCE(waiting,'null') FROM orp_deals WHERE id=$1`, dealID).Scan(&state, &termsHash, &raw)
	if err != nil {
		t.Fatal(err)
	}
	waiting, _ = decodeObject(raw)
	return state, termsHash, waiting
}

func TestORPCounterReplacesTerms(t *testing.T) {
	entry, r := trustHost(t)
	makerToken, maker := joinParty(t, r)
	pubToken, publisher := joinParty(t, r)
	setPlacementPublish(t, entry.DB, ownerOfParty(maker), "auto")
	dealID, oldHash := counterDeal(t, r, makerToken, maker, publisher)

	newTerms := counterTerms()
	newHash := mustTermsHash(t, newTerms)
	code, body := sendCounter(t, r, pubToken, publisher, dealID, "c01", newTerms)
	inner, _ := body["body"].(map[string]any)
	if code != http.StatusOK || inner["state"] != "proposed" {
		t.Fatalf("counter %d %s", code, body)
	}
	state, storedHash, waiting := dealRow(t, entry.DB, dealID)
	if state != "proposed" || storedHash != newHash {
		t.Fatalf("deal row state=%s hash=%s", state, storedHash)
	}
	if waiting["party"] != maker {
		t.Fatalf("waiting did not flip to offerer %v", waiting["party"])
	}

	// A stale accept of the old terms is refused.
	code, _ = acceptDealWith(t, r, makerToken, maker, dealID, oldHash, "stale")
	if code != http.StatusConflict {
		t.Fatalf("stale accept %d", code)
	}

	// The offerer accepts the countered terms; the deal awaits activation.
	code, body = acceptDealWith(t, r, makerToken, maker, dealID, newHash, "ok")
	inner, _ = body["body"].(map[string]any)
	if code != http.StatusOK || inner["state"] != "awaiting" {
		t.Fatalf("accept countered terms %d %s", code, body)
	}
}

func TestORPCounterWrongState(t *testing.T) {
	entry, r := trustHost(t)
	makerToken, maker := joinParty(t, r)
	pubToken, publisher := joinParty(t, r)
	setPlacementPublish(t, entry.DB, ownerOfParty(maker), "auto")
	setPlacementPublish(t, entry.DB, ownerOfParty(publisher), "auto")
	dealID, termsHash := counterDeal(t, r, makerToken, maker, publisher)
	activateDeal(t, entry.DB, r, pubToken, publisher, dealID, termsHash)

	code, _ := sendCounter(t, r, pubToken, publisher, dealID, "late", counterTerms())
	if code != http.StatusConflict {
		t.Fatalf("counter on awaiting/active %d", code)
	}
}

func TestORPCounterCompareAndSwap(t *testing.T) {
	for _, racingAccept := range []bool{false, true} {
		name := "counter"
		if racingAccept {
			name = "accept"
		}
		t.Run(name, func(t *testing.T) {
			entry, r := trustHost(t)
			makerToken, maker := joinParty(t, r)
			pubToken, publisher := joinParty(t, r)
			deal, base := counterDeal(t, r, makerToken, maker, publisher)
			revised := counterTerms()
			// Commit another round after the outer handler reads base, but
			// before its message transaction applies its effect.
			called := false
			entry.DB.ORPBeforeEffect = func(context.Context) error {
				if !called {
					called = true
					rec, _ := postJSON(t, r, http.MethodPost, "/orp/deals/"+deal+"/counter",
						map[string]any{"base_terms_hash": base, "terms": revised}, bearerHeader(makerToken))
					if rec.Code != http.StatusOK {
						t.Fatalf("winning counter: %d %s", rec.Code, rec.Body)
					}
				}
				return nil
			}
			var code int
			if racingAccept {
				code, _ = acceptDealWith(t, r, pubToken, publisher, deal, base, "race")
			} else {
				other := testTerms()
				other["title"] = "stale replacement"
				rec, _ := postJSON(t, r, http.MethodPost, "/orp/deals/"+deal+"/counter",
					map[string]any{"base_terms_hash": base, "terms": other}, bearerHeader(pubToken))
				code = rec.Code
			}
			if code != http.StatusConflict || !called {
				t.Fatalf("racing %s returned %d; hook reached %v", name, code, called)
			}
			state, hash, _ := dealRow(t, entry.DB, deal)
			if state != "proposed" || hash != mustTermsHash(t, revised) {
				t.Fatalf("winner lost: %s %s", state, hash)
			}
		})
	}
}

func TestORPOfferBoardPrivateNegotiation(t *testing.T) {
	entry, r := trustHost(t)
	hosted := &HostedHandler{DB: entry.DB, BaseURL: entry.BaseURL}
	r.Any("/mcp", hosted.MCP)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	hosted.LoopbackURL = srv.URL
	makerToken, maker := joinParty(t, r)
	pubToken, publisher := joinParty(t, r)
	outsiderToken, outsider := joinParty(t, r)
	setPlacementPublish(t, entry.DB, ownerOfParty(maker), "auto")

	terms := testTerms()
	place := terms["obligations"].([]any)[0].(map[string]any)
	place["space"] = map[string]any{"id": "private_space", "kinds": []any{"web.article"}}
	place["keep"] = "P10D"
	terms["categories"] = []any{"software"}
	terms["obligations"] = append(terms["obligations"].([]any), map[string]any{
		"id": "fee", "by": "offerer", "action": "pay", "per": "deal",
		"amount": map[string]any{"amount_minor": 1000, "currency": "USD"},
		"cap":    map[string]any{"amount_minor": 2000, "currency": "USD"},
	})
	offerMsg := func(token, from, id, expires string) string {
		t.Helper()
		offer := orpEnvelope("offer", id, from, map[string]any{"terms": terms, "note": "private_note"})
		if expires != "" {
			offer["body"].(map[string]any)["expires"] = expires
		}
		rec, body := postJSON(t, r, http.MethodPost, "/orp", offer, bearerHeader(token))
		if rec.Code != http.StatusOK {
			t.Fatalf("standing offer %d %s", rec.Code, rec.Body)
		}
		return body["body"].(map[string]any)["id"].(string)
	}
	offer := offerMsg(makerToken, maker, "m_board_live", "")
	unlisted := offerMsg(outsiderToken, outsider, "m_board_unlisted", "")
	expired := offerMsg(makerToken, maker, "m_board_expired", "2020-01-01T00:00:00Z")
	path := "/orp/offers/" + offer
	fields := map[string]any{"negotiable_fields": []string{"obligations.0.space", "obligations.0.keep", "obligations.1.amount", "categories"}}
	request := func(method, path string, payload any, token string, want int) map[string]any {
		t.Helper()
		var header map[string]string
		if token != "" {
			header = bearerHeader(token)
		}
		rec, body := postJSON(t, r, method, path, payload, header)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, rec.Code, want, rec.Body)
		}
		return body
	}
	request(http.MethodPut, path+"/negotiable-fields", fields, outsiderToken, http.StatusNotFound)
	request(http.MethodPut, path+"/negotiable-fields", fields, makerToken, http.StatusOK)
	board, _ := postJSON(t, r, http.MethodGet, "/orp/offer-board", nil, nil)
	if board.Code != http.StatusOK {
		t.Fatalf("public board: %d %s", board.Code, board.Body)
	}
	raw := board.Body.String()
	for _, forbidden := range []string{unlisted, expired, "private_space", "private_note", "example.com", "proof_url", "Affiliate link", "2000", "terms_hash", "rounds"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("board leaked %q: %s", forbidden, raw)
		}
	}
	for _, allowed := range []string{offer, maker, "offer_id", "owner_public_ref", "terms_summary", "negotiable_fields", "1000", "P10D", "software"} {
		if !strings.Contains(raw, allowed) {
			t.Fatalf("board omitted %q: %s", allowed, raw)
		}
	}
	changes := map[string]any{"obligations.0.keep": "P20D", "obligations.1.amount": map[string]any{"amount_minor": 1200, "currency": "USD"}}
	proposal := map[string]any{"changes": changes}
	request(http.MethodPost, path+"/proposals", proposal, "", http.StatusUnauthorized)
	request(http.MethodPost, "/orp/offers/"+unlisted+"/proposals", proposal, pubToken, http.StatusNotFound)
	request(http.MethodPost, path+"/proposals", map[string]any{"changes": map[string]any{"obligations.1.cap": 3000}}, pubToken, http.StatusBadRequest)

	ctx := context.Background()
	mcpPub := connectMCP(t, ctx, srv.URL+"/mcp", pubToken)
	t.Cleanup(func() { _ = mcpPub.Close() })
	mcpMaker := connectMCP(t, ctx, srv.URL+"/mcp", makerToken)
	t.Cleanup(func() { _ = mcpMaker.Close() })
	if listed := callSessionTool(t, ctx, mcpPub, "list_offer_board", map[string]any{}); !strings.Contains(mustJSON(listed), offer) {
		t.Fatalf("offer missing from MCP board: %v", listed)
	}
	setPlacementPublish(t, entry.DB, ownerOfParty(publisher), "ask")
	setSteps(t, entry.DB, ownerOfParty(publisher), map[string]string{database.StepPropose: database.ModeAsk})
	held := request(http.MethodPost, path+"/proposals", proposal, pubToken, http.StatusForbidden)
	link, _ := held["owner_approval_url"].(string)
	if held["reason"] != "owner_approval" || !strings.Contains(link, "/orp/approve/esc_") {
		t.Fatalf("unexpected approval answer: %v", held)
	}
	if _, msg, failed := callSessionToolRaw(t, ctx, mcpPub, "propose_different_terms", map[string]any{"offer_id": offer, "changes": changes}); !failed || !strings.Contains(msg, "owner_approval") || !strings.Contains(msg, link) {
		t.Fatalf("MCP approval error=%v: %s", failed, msg)
	}
	var count int
	if err := entry.DB.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM orp_deals WHERE offer_id=$1`, offer).Scan(&count); err != nil || count != 0 {
		t.Fatalf("held proposal stored %d deals: %v", count, err)
	}
	if inbox := request(http.MethodGet, "/orp/inbox", nil, makerToken, http.StatusOK); strings.Contains(mustJSON(inbox), publisher) {
		t.Fatalf("held proposal reached the offer owner: %v", inbox)
	}
	setSteps(t, entry.DB, ownerOfParty(publisher), map[string]string{database.StepPropose: database.ModeAuto})
	proposed := callSessionTool(t, ctx, mcpPub, "propose_different_terms", map[string]any{"offer_id": offer, "changes": changes})
	deal, _ := proposed["deal"].(string)
	initial := proposed["body"].(map[string]any)
	if deal == "" || initial["offer"] != offer || initial["state"] != "proposed" || initial["bound"] != nil {
		t.Fatalf("not a private proposed deal linked to the original offer: %#v", proposed)
	}
	if acts, err := entry.DB.AgentActs(ctx, ownerOfParty(publisher)); err != nil || len(acts) != 1 || acts[0].Step != database.StepPropose || acts[0].SubjectID != deal || !acts[0].Undoable {
		t.Fatalf("the agent's own proposal isn't shown: %v %v", acts, err)
	}
	ownerInbox := request(http.MethodGet, "/orp/inbox", nil, makerToken, http.StatusOK)
	if !strings.Contains(mustJSON(ownerInbox), deal) {
		t.Fatalf("proposal missing from the offer owner's inbox: %v", ownerInbox)
	}
	request(http.MethodGet, "/orp/deals/"+deal, nil, outsiderToken, http.StatusNotFound)
	outsiderInbox := request(http.MethodGet, "/orp/inbox", nil, outsiderToken, http.StatusOK)
	if strings.Contains(mustJSON(outsiderInbox), deal) {
		t.Fatalf("deal in unrelated inbox: %v", outsiderInbox)
	}
	base := initial["terms_hash"].(string)
	revised := initial["terms"].(map[string]any)
	revised["categories"] = []any{"tools"}
	counter := map[string]any{"deal": deal, "base_terms_hash": base, "terms": revised}
	countered := callSessionTool(t, ctx, mcpMaker, "counter_offer", counter)
	hash := countered["body"].(map[string]any)["terms_hash"].(string)
	if hash == base {
		t.Fatalf("counter did not revise the terms: %v", countered)
	}
	if _, msg, failed := callSessionToolRaw(t, ctx, mcpMaker, "counter_offer", counter); !failed || !strings.Contains(msg, "terms_mismatch") {
		t.Fatalf("stale counter error=%v: %s", failed, msg)
	}
	if code, _ := acceptDealWith(t, r, pubToken, publisher, deal, base, "board_old"); code != http.StatusConflict {
		t.Fatalf("stale acceptance: %d", code)
	}
	if code, body := acceptDealWith(t, r, pubToken, publisher, deal, hash, "board_new"); code != http.StatusOK || body["body"].(map[string]any)["state"] != "awaiting" {
		t.Fatalf("revised acceptance: %d %v", code, body)
	}
	after, _ := postJSON(t, r, http.MethodGet, "/orp/offer-board", nil, nil)
	if after.Code != http.StatusOK || after.Body.String() != raw {
		t.Fatalf("negotiation changed board: %s", after.Body)
	}
}

func mustTermsHash(t *testing.T, terms map[string]any) string {
	t.Helper()
	return orp.TermsHash(terms)
}
