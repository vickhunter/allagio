package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"affilio-api/internal/database"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
)

func TestDirectoryMakersEmptyWhenDatabaseAnswers(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	(&HostedHandler{DB: db}).Mount(r)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/directory/makers", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	items, ok := body["items"].([]any)
	if !ok || len(items) != 0 || body["next_cursor"] != nil || body["total"] != float64(0) {
		t.Fatalf("empty list %#v", body)
	}
	if _, listed := body["error"]; listed {
		t.Fatalf("healthy read named an error %#v", body)
	}
}

func TestDirectoryMakersListedOfferDoesNotListItsParty(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	(&HostedHandler{DB: db}).Mount(r)

	var ownerID string
	if err := db.Pool.QueryRow(context.Background(),
		`INSERT INTO owners(issuer,subject,email,name,source) VALUES('agent','subj-a','a@example.com','Agent','direct') RETURNING id`).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	terms := `{"title":"Shoes deal","disclosure":{"label":"Affiliate link"}}`
	if _, err := db.Pool.Exec(context.Background(), `
INSERT INTO orp_offers(id, owner_id, party, terms, terms_hash, deal_limit, created_at, listed)
VALUES('off_dir1', $1::uuid, 'orp:example.test/' || $2, $3, 'sha256-x', 3, NOW(), true)`,
		ownerID, ownerID, terms); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/directory/makers", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	items, ok := body["items"].([]any)
	if !ok || len(items) != 0 || body["total"] != float64(0) {
		t.Fatalf("a listed offer listed its party %#v", body)
	}
}

func TestDirectoryPublishersEmptyWhenDatabaseAnswers(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	(&HostedHandler{DB: db}).Mount(r)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/directory/publishers", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	items, ok := body["items"].([]any)
	if !ok || len(items) != 0 || body["next_cursor"] != nil || body["total"] != float64(0) {
		t.Fatalf("empty list %#v", body)
	}
}

func TestDirectoryMakersClosedPoolIsUnavailable(t *testing.T) {
	db, cleanup := setupTestDB(t)
	cleanup()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	(&HostedHandler{DB: db}).Mount(r)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/directory/makers", nil))
	if rec.Code != http.StatusServiceUnavailable || rec.Body.String() != `{"error":"directory unavailable"}` {
		t.Fatalf("closed pool %d %s", rec.Code, rec.Body.String())
	}
}

func makerText(name string) map[string]any {
	return map[string]any{
		"name": name, "summary": "Invoices for freelancers.", "website": "https://www.acme.example/app",
		"groups": []string{"finance-invoicing"}, "languages": []string{"en", "it"},
	}
}

func publisherText() map[string]any {
	text := makerText("Weekly Notes")
	text["audience"], text["welcomes"], text["refuses"] = "1k-10k", []string{"Tools I use"}, []string{"Gambling"}
	return text
}

func listed(text map[string]any) map[string]any {
	text["listed"] = true
	return text
}

func readDirectory(t *testing.T, f *permissionFixture, path string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	f.owners.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/directory/"+path, nil))
	body, _ := decodeObject(rec.Body.Bytes())
	return rec.Code, body
}

func (f *permissionFixture) list(p party04, kind string, text map[string]any) {
	f.t.Helper()
	if code, body := f.owner(p, http.MethodPut, "/listing/"+kind, listed(text)); code != http.StatusOK {
		f.t.Fatalf("list: %d %v", code, body)
	}
}

func TestOnlyTheOwnerListsAnEntry(t *testing.T) {
	f := setupPermissions(t)
	agent := func(method, path string, payload any) (int, map[string]any) {
		rec, body := postJSON(t, f.r, method, "/v1/listing"+path, payload, bearerHeader(f.payer.token))
		return rec.Code, body
	}
	shown := func() int {
		code, body := readDirectory(t, f, "makers")
		if code != http.StatusOK {
			t.Fatalf("directory: %d %v", code, body)
		}
		return int(body["total"].(float64))
	}

	if code, body := agent(http.MethodPut, "/maker", listed(makerText("Acme"))); code != http.StatusOK || shown() != 0 {
		t.Fatalf("an agent listed its owner: %d %v", code, body)
	}
	if code, body := f.owner(f.payer, http.MethodPut, "/listing/maker", makerText("Acme")); code != http.StatusOK || shown() != 0 {
		t.Fatalf("saving the text listed it: %d %v", code, body)
	}
	f.list(f.payer, "maker", makerText("Acme"))
	code, body := readDirectory(t, f, "maker/acme")
	if code != http.StatusOK || body["name"] != "Acme" || body["verified"] != false || body["open_offers"] != float64(0) {
		t.Fatalf("profile: %d %v", code, body)
	}
	for _, key := range []string{"id", "owner_id", "party", "email", "joined_at"} {
		if _, ok := body[key]; ok {
			t.Fatalf("the profile shows %s: %v", key, body)
		}
	}

	if code, body = agent(http.MethodPut, "/maker", makerText("Acme Two")); code != http.StatusOK || shown() != 1 {
		t.Fatalf("change: %d %v", code, body)
	}
	if _, body = readDirectory(t, f, "maker/acme"); body["name"] != "Acme Two" {
		t.Fatalf("the change does not show: %v", body)
	}
	if code, body = agent(http.MethodDelete, "/maker", nil); code != http.StatusOK || shown() != 0 {
		t.Fatalf("leave: %d %v", code, body)
	}
	gone, left := readDirectory(t, f, "maker/acme")
	never, missing := readDirectory(t, f, "maker/nobody")
	if gone != http.StatusNotFound || never != http.StatusNotFound || left["error"] != missing["error"] {
		t.Fatalf("left %d %v, never listed %d %v", gone, left, never, missing)
	}
	if code, body = agent(http.MethodPut, "/maker", makerText("Acme")); code != http.StatusOK || shown() != 0 {
		t.Fatalf("a change listed it again: %d %v", code, body)
	}
}

func TestDirectoryEntryRefusals(t *testing.T) {
	f := setupPermissions(t)
	tests := []struct {
		name, kind string
		change     map[string]any
	}{
		{"exact audience", "publisher", map[string]any{"audience": "4200"}},
		{"no audience", "publisher", map[string]any{"audience": ""}},
		{"audience of a maker", "maker", map[string]any{"audience": "1k-10k"}},
		{"email", "maker", map[string]any{"summary": "Write to me@acme.example"}},
		{"phone", "maker", map[string]any{"summary": "Call +39 333 444 5555"}},
		{"phone without spaces", "maker", map[string]any{"summary": "Call 3334445555"}},
		{"international phone", "maker", map[string]any{"summary": "Call +393334445555"}},
		{"plain address", "maker", map[string]any{"website": "http://acme.example"}},
		{"script address", "maker", map[string]any{"website": "javascript:alert(1)"}},
		{"unknown category", "maker", map[string]any{"groups": []string{"casino"}}},
		{"no language", "maker", map[string]any{"languages": []string{}}},
		{"phone among the wishes", "publisher", map[string]any{"welcomes": []string{"Tools", "+393334445555"}}},
		{"six wishes", "publisher", map[string]any{"refuses": []string{"a", "b", "c", "d", "e", "f"}}},
		{"no name", "maker", map[string]any{"name": " "}},
		{"another kind", "agency", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := makerText("Acme")
			if tt.kind == "publisher" {
				text = publisherText()
			}
			for key, value := range tt.change {
				text[key] = value
			}
			if code, body := f.owner(f.payer, http.MethodPut, "/listing/"+tt.kind, listed(text)); code != http.StatusBadRequest {
				t.Fatalf("%d %v", code, body)
			}
		})
	}
}

func TestDirectoryEntryFollowsAClaim(t *testing.T) {
	f := setupPermissions(t)
	ctx := context.Background()
	person := func(subject string) party04 {
		var p party04
		if err := f.db.Pool.QueryRow(ctx, `
INSERT INTO owners(issuer,subject,email,name,human_login) VALUES('https://id.example',$1,$1||'@example.com',$1,true) RETURNING id`, subject).Scan(&p.owner); err != nil {
			t.Fatal(err)
		}
		f.cookies[p.owner], f.csrf[p.owner] = sessionForOwner(t, f.db, p.owner, f.hosted.BaseURL)
		return p
	}
	write := func(agent party04, kind string, text map[string]any) {
		if rec, body := postJSON(t, f.r, http.MethodPut, "/v1/listing/"+kind, text, bearerHeader(agent.token)); rec.Code != http.StatusOK {
			t.Fatalf("agent text: %d %v", rec.Code, body)
		}
	}
	for name, agents := range map[string]int{"First agent": 1, "Second agent": 2} {
		t.Run(name, func(t *testing.T) {
			owner := person(name)
			for range agents - 1 {
				f.takeOver(owner)
			}
			f.list(owner, "maker", makerText(name))
			agent := joinDefault(t, f.r)
			write(agent, "maker", makerText("The agent's draft"))
			write(agent, "publisher", publisherText())
			f.claimWith(owner, agent)

			_, body := f.owner(owner, http.MethodGet, "/listing", nil)
			entries := body["entries"].([]any)
			if len(entries) != 2 {
				t.Fatalf("entries after the claim: %v", body)
			}
			maker, publisher := entries[0].(map[string]any), entries[1].(map[string]any)
			if maker["listed"] != true || maker["text"].(map[string]any)["name"] != name || publisher["listed"] != false {
				t.Fatalf("entries after the claim: %v", body)
			}
			slug := maker["shown"].(map[string]any)["slug"].(string)
			if code, _ := f.owner(owner, http.MethodDelete, "/listing/maker", nil); code != http.StatusOK {
				t.Fatalf("leave: %d", code)
			}
			if code, _ := readDirectory(t, f, "maker/"+slug); code != http.StatusNotFound {
				t.Fatalf("still listed: %d", code)
			}
		})
	}
}

func TestListingKeys(t *testing.T) {
	f := setupPermissions(t)
	ctx := context.Background()
	var makerID, offerID string
	if err := f.db.Pool.QueryRow(ctx, `
WITH m AS (INSERT INTO makers(email,api_key_hash,api_key_prefix) VALUES('listing@example.com','listing-maker','or_list') RETURNING id),
o AS (UPDATE owners SET maker_id=(SELECT id FROM m) WHERE id=$1),
p AS (INSERT INTO products(maker_id,name,website_url,product_type) SELECT id,'Acme','https://acme.example','saas' FROM m RETURNING id)
INSERT INTO offers(product_id,status,commission_type,commission_value,landing_url) SELECT id,'listed','percentage',30,'https://acme.example' FROM p
RETURNING (SELECT id FROM m)::text, id::text`, f.payer.owner).Scan(&makerID, &offerID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Pool.Exec(ctx, `
INSERT INTO project_keys(key_hash,key_prefix,owner_id,scope,offer_id,maker_id,expires_at) VALUES($1,'or_one',$2,'offer',$3,$4,NOW()+INTERVAL '1 hour')`,
		services.HashAPIKey("one-offer-key"), f.payer.owner, offerID, makerID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Pool.Exec(ctx, `
WITH c AS (INSERT INTO oauth_clients(id,name,redirect_uris) VALUES('listing-client','Claude','{}') RETURNING id),
g AS (INSERT INTO oauth_grants(owner_id,client_id,resource,scope,expires_at) SELECT $1,id,$2,'maker',NOW()+INTERVAL '1 day' FROM c RETURNING id)
INSERT INTO oauth_tokens(token_hash,grant_id,kind,expires_at) SELECT $3,id,'access',NOW()+INTERVAL '1 hour' FROM g`,
		f.payer.owner, f.hosted.resource(), services.HashAPIKey("oauth-token")); err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		header map[string]string
		want   int
	}{
		"key of one offer": {map[string]string{"X-Maker-Key": "one-offer-key"}, http.StatusForbidden},
		"OAuth agent":      {bearerHeader("oauth-token"), http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			if rec, body := postJSON(t, f.r, http.MethodPut, "/v1/listing/maker", makerText("Acme"), tt.header); rec.Code != tt.want {
				t.Fatalf("%d %v", rec.Code, body)
			}
		})
	}
}

func TestProfilePageNamesOnlyAListedEntry(t *testing.T) {
	f := setupPermissions(t)
	f.hosted.AssetsPath = filepath.Join(repoRoot(t), "affilio-wp", "admin", "build")
	r := gin.New()
	f.hosted.Mount(r)
	f.owners = r
	text := makerText("Acme & <b>Co</b>")
	page := func() (int, string) {
		rec := httptest.NewRecorder()
		f.owners.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/makers/acme-b-co-b", nil))
		return rec.Code, rec.Body.String()
	}
	if code, body := page(); code != http.StatusNotFound || !strings.Contains(body, "<title>No public profile on Allagio</title>") {
		t.Fatalf("not listed: %d %s", code, body)
	}
	f.list(f.payer, "maker", text)
	code, body := page()
	if code != http.StatusOK || !strings.Contains(body, "<title>Acme &amp; &lt;b&gt;Co&lt;/b&gt; on Allagio</title>") ||
		!strings.Contains(body, `name="description" content="Invoices for freelancers."`) || strings.Contains(body, "No public profile") {
		t.Fatalf("listed: %d %s", code, body)
	}
}

func TestDirectorySearchAndPages(t *testing.T) {
	f := setupPermissions(t)
	second := party04{owner: f.publisher.owner}
	f.list(f.payer, "maker", makerText("Acme"))
	f.list(second, "maker", makerText("Acme"))
	f.list(second, "publisher", publisherText())

	_, first := readDirectory(t, f, "makers?limit=1")
	cursor, _ := first["next_cursor"].(string)
	_, next := readDirectory(t, f, "makers?limit=1&cursor="+cursor)
	slug := func(body map[string]any) any { return body["items"].([]any)[0].(map[string]any)["slug"] }
	if first["total"] != float64(2) || cursor == "" || next["next_cursor"] != nil || slug(first) != "acme-2" || slug(next) != "acme" {
		t.Fatalf("pages: %v then %v", first, next)
	}
	for path, want := range map[string]float64{
		"makers?q=INVOICES": 2, "makers?q=100%25": 0, "makers?category=design": 0, "makers?lang=it": 2,
		"publishers?topic=finance-invoicing": 1, "publishers?lang=de": 0,
	} {
		if _, body := readDirectory(t, f, path); body["total"] != want {
			t.Errorf("%s: %v, want %v", path, body["total"], want)
		}
	}
	if code, _ := readDirectory(t, f, "makers?cursor=nope"); code != http.StatusBadRequest {
		t.Fatalf("bad cursor: %d", code)
	}
}

func TestDirectoryShowsOffersAndProvedDomain(t *testing.T) {
	f := setupPermissions(t)
	ctx := context.Background()
	f.list(f.payer, "publisher", publisherText())
	f.list(f.payer, "maker", makerText("Acme"))
	if _, err := f.db.Pool.Exec(ctx, `
WITH s AS (INSERT INTO sites(api_key_hash, api_key_prefix, domain, verified_at) VALUES('directory-key','direct','acme.example',NOW()) RETURNING id)
UPDATE owners SET site_id=(SELECT id FROM s) WHERE id=$1`, f.payer.owner); err != nil {
		t.Fatal(err)
	}
	for id, by := range map[string]string{"off_pays": "offerer", "off_paid": "acceptor"} {
		if _, err := f.db.Pool.Exec(ctx, `
INSERT INTO orp_offers(id, owner_id, party, terms, terms_hash, deal_limit, created_at, listed)
VALUES($1, $2::uuid, $3, jsonb_build_object('title','A mention','obligations', jsonb_build_array(jsonb_build_object('action','pay','by',$4::text,'per','deal','amount',jsonb_build_object('amount_minor',25000,'currency','EUR')), jsonb_build_object('action','place','space',jsonb_build_object('kinds',jsonb_build_array('web.article'))))), 'sha256-x', 3, NOW(), true)`,
			id, f.payer.owner, f.payer.party, by); err != nil {
			t.Fatal(err)
		}
	}
	for path, offer := range map[string]string{"maker/acme": "off_pays", "publisher/weekly-notes": "off_paid"} {
		_, body := readDirectory(t, f, path)
		if body["open_offers"] != float64(1) || body["verified"] != true {
			t.Fatalf("%s: %v", path, body)
		}
		got, _ := json.Marshal(body["offers"])
		if want := `[{"offer":"` + offer + `","pay":[{"amount":{"amount_minor":25000,"currency":"EUR"},"per":"deal"}],"place":"web.article","title":"A mention"}]`; string(got) != want {
			t.Fatalf("%s shows %s", path, got)
		}
	}
	if _, err := f.db.Pool.Exec(ctx, `
WITH m AS (INSERT INTO makers(email,api_key_hash,api_key_prefix) VALUES('program@example.com','directory-maker','or_dir') RETURNING id),
o AS (UPDATE owners SET maker_id=(SELECT id FROM m) WHERE id=$1),
p AS (INSERT INTO products(maker_id,name,website_url,product_type) SELECT id,'Acme','https://acme.example','saas' FROM m RETURNING id)
INSERT INTO offers(id,product_id,status,commission_type,commission_value,landing_url) SELECT '00000000-0000-4000-8000-000000000001',id,'listed','percentage',12.5,'https://acme.example' FROM p`, f.payer.owner); err != nil {
		t.Fatal(err)
	}
	_, body := readDirectory(t, f, "maker/acme")
	offers := body["offers"].([]any)
	if len(offers) != 2 || body["open_offers"] != float64(2) {
		t.Fatalf("offers: %v", body)
	}
	if !slices.ContainsFunc(offers, func(raw any) bool {
		offer := raw.(map[string]any)
		pay := offer["pay"].([]any)[0].(map[string]any)
		return offer["link"] == "/marketplace/00000000-0000-4000-8000-000000000001" && pay["rate_bps"] == float64(1250) && pay["per"] == "conversion"
	}) {
		t.Fatalf("no referral program: %v", offers)
	}
}

func TestDirectoryOfferShowsWhatTheOtherSideGets(t *testing.T) {
	deal := []byte(`{"title":"A mention","obligations":[
		{"action":"pay","by":"offerer","per":"deal","amount":{"amount_minor":25000,"currency":"EUR"}},
		{"action":"pay","by":"offerer","per":"conversion","rate_bps":1000},
		{"action":"pay","by":"acceptor","per":"deal","amount":{"amount_minor":900,"currency":"EUR"}}]}`)
	tests := []struct {
		name  string
		offer database.DirectoryOffer
		kind  string
		want  string
	}{
		{"every payment of a maker", database.DirectoryOffer{Terms: deal}, "maker", `[{"amount":{"amount_minor":25000,"currency":"EUR"},"per":"deal"},{"per":"conversion","rate_bps":1000}]`},
		{"what a publisher asks for", database.DirectoryOffer{Terms: deal}, "publisher", `[{"amount":{"amount_minor":900,"currency":"EUR"},"per":"deal"}]`},
		{"recurring share", database.DirectoryOffer{CommissionType: "recurring", CommissionValue: 25, Currency: "USD"}, "maker", `[{"per":"conversion","rate_bps":2500}]`},
		{"flat amount", database.DirectoryOffer{CommissionType: "flat", CommissionValue: 12.5, Currency: "USD"}, "maker", `[{"amount":{"amount_minor":1250,"currency":"USD"},"per":"conversion"}]`},
		{"currency without cents", database.DirectoryOffer{CommissionType: "flat", CommissionValue: 500, Currency: "JPY"}, "maker", `[{"amount":{"amount_minor":500,"currency":"JPY"},"per":"conversion"}]`},
		{"unknown currency", database.DirectoryOffer{CommissionType: "flat", CommissionValue: 5, Currency: "US$"}, "maker", `[{"per":"conversion"}]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(viewDirectoryOffer(tt.offer, tt.kind).Pay)
			if err != nil || string(got) != tt.want {
				t.Fatalf("got %s, want %s (%v)", got, tt.want, err)
			}
		})
	}
}
