package handlers

import (
	"context"
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
)

func listSearchSpace(t *testing.T, db *database.DB, r http.Handler, id string, space map[string]any) string {
	t.Helper()
	token, party := joinParty(t, r)
	space["id"] = id
	rec, _ := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("space", "m_put_"+id, party, map[string]any{"action": "put", "space": space}), bearerHeader(token))
	if rec.Code != http.StatusOK {
		t.Fatalf("space put %d %s", rec.Code, rec.Body.String())
	}
	if listed, err := listSpaceAs(db, ownerOfParty(party), id); err != nil || !listed {
		t.Fatalf("owner list %v %v", listed, err)
	}
	return party
}

func listSearchOffer(t *testing.T, db *database.DB, r http.Handler, id string, terms map[string]any) string {
	t.Helper()
	token, party := joinParty(t, r)
	rec, body := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("offer", id, party, map[string]any{"terms": terms}), bearerHeader(token))
	if rec.Code != http.StatusOK {
		t.Fatalf("offer %d %s", rec.Code, rec.Body.String())
	}
	offerID, _ := docBody(t, body)["id"].(string)
	if _, err := db.Pool.Exec(context.Background(), `UPDATE orp_offers SET listed=true WHERE id=$1`, offerID); err != nil {
		t.Fatal(err)
	}
	return offerID
}

func articleSpace(title string) map[string]any {
	return map[string]any{
		"kind": "web.article", "platform": "web", "title": title,
		"locator":  "https://field-notes.example/posts",
		"topics":   []any{"software.ai"},
		"audience": map[string]any{"size": "1k-10k"},
	}
}

func searchCards(t *testing.T, items []any, card string) []string {
	t.Helper()
	ids := []string{}
	for _, item := range items {
		found, _ := item.(map[string]any)[card].(map[string]any)
		if id, _ := found["id"].(string); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

func suggestFor(t *testing.T, r http.Handler, body map[string]any) map[string]any {
	t.Helper()
	rec, doc := postJSON(t, r, http.MethodPost, "/orp/suggest", body, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("suggest %d %s", rec.Code, rec.Body.String())
	}
	if err := orp.ValidateAgainst(filepath.Join(orpRepoRoot(t), "docs", "protocol", "schema", "0.4", "http", "suggest-response.schema.json"), doc); err != nil {
		t.Fatalf("suggest schema: %v\n%s", err, rec.Body.String())
	}
	return doc
}

func TestSpaceSearchFindsShortWordsAndKinds(t *testing.T) {
	entry, r := trustHost(t)
	listSearchSpace(t, entry.DB, r, "sp_article", articleSpace("Field notes on machine learning"))
	token, reader := joinParty(t, r)
	for i, query := range []string{"AI", "blog", "blogs", "blog,", "learning", "software"} {
		rec, body := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("discover", "m_short_"+itoa(i), reader, map[string]any{"want": "spaces", "query": query}), bearerHeader(token))
		items, _ := docBody(t, body)["items"].([]any)
		if rec.Code != http.StatusOK || len(items) != 1 {
			t.Errorf("query %q returned %d %s", query, rec.Code, rec.Body.String())
		}
	}
	for i, query := range []string{"the of", "gardening", "air"} {
		_, body := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("discover", "m_none_"+itoa(i), reader, map[string]any{"want": "spaces", "query": query}), bearerHeader(token))
		if inner := docBody(t, body); inner["empty_reason"] != "no_match" {
			t.Errorf("query %q returned %v", query, inner)
		}
	}
}

func TestSpaceSearchRanksBestFirst(t *testing.T) {
	entry, r := trustHost(t)
	listSearchSpace(t, entry.DB, r, "sp_best", articleSpace("Machine learning for gardeners"))
	listSearchSpace(t, entry.DB, r, "sp_newer", articleSpace("Machine shop diary"))
	token, reader := joinParty(t, r)
	_, body := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("discover", "m_rank_01", reader, map[string]any{"want": "spaces", "query": "machine learning gardeners", "limit": 1}), bearerHeader(token))
	items, _ := docBody(t, body)["items"].([]any)
	if ids := searchCards(t, items, "space"); len(ids) != 1 || ids[0] != "sp_best" {
		t.Fatalf("ranked %v", ids)
	}
}

func TestSuggestFindsSpacesAndStandingOffers(t *testing.T) {
	entry, r := trustHost(t)
	party := listSearchSpace(t, entry.DB, r, "sp_article", articleSpace("Field notes on machine learning"))
	offerID := listSearchOffer(t, entry.DB, r, "m_offer_01", testTerms())

	doc := suggestFor(t, r, map[string]any{"text": "AI blog"})
	items := doc["items"].([]any)
	if ids := searchCards(t, items, "space"); len(ids) != 1 || ids[0] != "sp_article" {
		t.Fatalf("spaces %v", doc)
	}
	item := items[0].(map[string]any)
	space := item["space"].(map[string]any)
	if item["party"] != party || space["locator"] != nil || space["audience"].(map[string]any)["size"] != "1k-10k" {
		t.Fatalf("space card %v", item)
	}
	if ids := searchCards(t, suggestFor(t, r, map[string]any{"text": "zqtestmention"})["items"].([]any), "offer"); len(ids) != 1 || ids[0] != offerID {
		t.Fatalf("offers %v", ids)
	}
	if doc := suggestFor(t, r, map[string]any{"text": "zqnothing"}); doc["empty_reason"] != "no_match" {
		t.Fatalf("no match %v", doc)
	}
}

func TestSearchIgnoresContactDetailsInMatchesAndReasons(t *testing.T) {
	f := setupPermissions(t)
	f.listed(f.payer, "Zqtestmention notes")
	listSearchOffer(t, f.db, f.r, "m_notes_01", testTerms())
	space := articleSpace("Zqtestmention notes")
	delete(space, "locator")
	listSearchSpace(t, f.db, f.r, "sp_notes", space)

	discover := func(want, text string) map[string]any {
		body := map[string]any{"want": want}
		query, context, _ := strings.Cut(text, " ")
		if query != "" {
			body["query"] = query
		}
		if context != "" {
			body["context"] = map[string]any{"text": context}
		}
		code, reply := f.send(f.publisher, orp.Version, "discover", "", body)
		if code != http.StatusOK {
			t.Fatalf("discover %s: %d %v", want, code, reply)
		}
		return docBody(t, reply)
	}
	for _, tc := range []struct {
		name   string
		search func(string) map[string]any
		count  int
	}{
		{"suggest", func(text string) map[string]any {
			return suggestFor(t, f.r, map[string]any{"text": text})
		}, 2},
		{"offers", func(text string) map[string]any { return discover("offers", text) }, 1},
		{"spaces", func(text string) map[string]any { return discover("spaces", text) }, 1},
		{"requests", func(text string) map[string]any {
			doc := f.request(f.publisher, http.MethodGet, "?text="+url.QueryEscape(text), nil, http.StatusOK)
			return map[string]any{"items": doc["requests"]}
		}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const contacts = "@notes notes@inbox.example +15555550100"
			want := tc.search("zqtestmention")
			if len(want["items"].([]any)) != tc.count {
				t.Fatalf("topic matches %v", want)
			}
			if got := tc.search("zqtestmention " + contacts); !reflect.DeepEqual(got, want) {
				t.Errorf("contacts changed topic matches: %v", got)
			}
			if got := tc.search(contacts); !reflect.DeepEqual(got, tc.search("zqnothing")) || len(got["items"].([]any)) != 0 {
				t.Errorf("contacts alone: %v", got)
			}
			if tc.name != "suggest" && len(tc.search("")["items"].([]any)) != tc.count {
				t.Error("empty search did not list everything")
			}
		})
	}
}

func TestBuyerListsAPaidOffer(t *testing.T) {
	entry, r := trustHost(t)
	terms := testTerms()
	terms["obligations"] = []any{
		map[string]any{"id": "place", "by": "acceptor", "action": "place", "destination": "https://product.example/start", "space": map[string]any{"kinds": []any{"web.article"}}, "proof": []any{"link"}},
		map[string]any{"id": "pay", "by": "offerer", "action": "pay", "per": "deal", "amount": map[string]any{"amount_minor": 8000, "currency": "EUR"}, "after": "place"},
	}
	offerID := listSearchOffer(t, entry.DB, r, "m_buyer_01", terms)
	items := suggestFor(t, r, map[string]any{"text": "zqtestmention", "want": []any{"earn"}})["items"].([]any)
	if ids := searchCards(t, items, "offer"); len(ids) != 1 || ids[0] != offerID {
		t.Fatalf("offers %v", ids)
	}
	hash := items[0].(map[string]any)["offer"].(map[string]any)["terms_hash"]
	token, publisher := joinParty(t, r)
	rec, body := postJSON(t, r, http.MethodPost, "/orp", orpEnvelope("accept", "m_buyer_02", publisher, map[string]any{"offer": offerID, "terms_hash": hash}), bearerHeader(token))
	if rec.Code != http.StatusOK || docBody(t, body)["acceptor"] != publisher {
		t.Fatalf("accept %d %s", rec.Code, rec.Body.String())
	}
}

func TestSuggestFiltersSpacesAndOffersByKind(t *testing.T) {
	entry, r := trustHost(t)
	space := articleSpace("Zqtestmention field notes")
	space["accepts"] = []any{"swap"}
	listSearchSpace(t, entry.DB, r, "sp_swap", space)
	listSearchOffer(t, entry.DB, r, "m_offer_02", testTerms())
	for _, tc := range []struct {
		name          string
		filter        map[string]any
		spaces, offer int
	}{
		{"everything", map[string]any{}, 1, 1},
		{"earn", map[string]any{"want": []any{"earn"}}, 0, 1},
		{"grow", map[string]any{"want": []any{"grow"}}, 1, 0},
		{"swap", map[string]any{"kinds": []any{"swap"}}, 1, 0},
		{"sponsored", map[string]any{"kinds": []any{"sponsored"}}, 0, 1},
	} {
		tc.filter["text"] = "zqtestmention"
		items := suggestFor(t, r, tc.filter)["items"].([]any)
		if spaces, offers := searchCards(t, items, "space"), searchCards(t, items, "offer"); len(spaces) != tc.spaces || len(offers) != tc.offer {
			t.Errorf("%s returned spaces %v and offers %v", tc.name, spaces, offers)
		}
	}
}

func TestSuggestKeepsUnlistedSpacesPrivate(t *testing.T) {
	_, r := trustHost(t)
	token, party := joinParty(t, r)
	putSpace(t, r, token, party, "m_private_1", "sp_private")
	if doc := suggestFor(t, r, map[string]any{"text": "Indie Stack Weekly newsletter"}); len(doc["items"].([]any)) != 0 {
		t.Fatalf("unlisted space shown %v", doc)
	}
}

func TestJoinRefusesEmptyBearer(t *testing.T) {
	entry, r := trustHost(t)
	for _, header := range []string{"Bearer", "Bearer ", "bearer", "Bearer two words"} {
		rec := postRaw(t, r, "/orp/join", `{}`, map[string]string{"Authorization": header})
		_, codes := problemCodes(t, rec)
		if rec.Code != http.StatusBadRequest || !sameCodes(codes, []string{"join_bearer_unknown"}) {
			t.Errorf("header %q returned %d %s", header, rec.Code, rec.Body.String())
		}
	}
	if n := countRows(t, entry.DB, `SELECT COUNT(*) FROM agent_join_tokens`); n != 0 {
		t.Fatalf("minted %d tokens", n)
	}
}

func TestGetOfferWithAnIDOfAnotherKind(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	_, key := createTestMaker(t, db)
	r := newMakerRouter(db)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/v1/maker/offers/ofr_0123456789abcdef"},
		{http.MethodGet, "/v1/maker/offers/not-an-id"},
		{http.MethodPatch, "/v1/maker/offers/ofr_0123456789abcdef"},
		{http.MethodPost, "/v1/maker/offers/ofr_0123456789abcdef/submit"},
		{http.MethodGet, "/v1/maker/offers/ofr_0123456789abcdef/matches"},
	} {
		rec, _ := doJSON(t, r, tc.method, tc.path, key, map[string]any{})
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s returned %d %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	_, body := doJSON(t, r, http.MethodGet, "/v1/maker/offers/ofr_0123456789abcdef", key, nil)
	if message, _ := body["message"].(string); !strings.Contains(message, "list_offer_board") {
		t.Fatalf("no pointer to the right tool: %v", body)
	}
}

func TestSearchSentenceFindsASwap(t *testing.T) {
	entry, r := trustHost(t)
	listSearchOffer(t, entry.DB, r, "m_other_01", testTerms())
	swap := swapProofTerms("Mention swap between two gardening newsletters")
	swap["obligations"] = swap["obligations"].([]any)[:2]
	offerID := listSearchOffer(t, entry.DB, r, "m_swap_01", swap)
	items := suggestFor(t, r, map[string]any{"text": "We would like to swap one mention for one mention with a newsletter that writes about gardening and automation."})["items"].([]any)
	if ids := searchCards(t, items, "offer"); len(ids) == 0 || ids[0] != offerID {
		t.Fatalf("offers %v", ids)
	}
	if rec, body := postJSON(t, r, http.MethodPost, "/orp/suggest", map[string]any{"want": "a newsletter"}, nil); rec.Code != http.StatusBadRequest || !strings.Contains(mustJSON(body), "text is required") {
		t.Fatalf("missing text %d %v", rec.Code, body)
	}
}
