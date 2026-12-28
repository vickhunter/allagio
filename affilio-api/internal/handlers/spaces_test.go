package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"affilio-api/internal/orp"
	"affilio-api/internal/services"
)

func blog() map[string]any {
	return map[string]any{
		"title": "Notes on building with AI", "kind": "web.article", "url": "https://notes.example/blog", "topics": []any{"software.ai"},
		"languages": []any{"it"}, "audience": "1k-10k", "welcomes": []any{"sponsored", "swap"},
	}
}

func with(fields map[string]any, name string, value any) map[string]any {
	fields[name] = value
	return fields
}

func (f *permissionFixture) spaces(p party04, method, path string, payload any, want int) map[string]any {
	f.t.Helper()
	rec, body := postJSON(f.t, f.r, method, "/v1/spaces"+path, payload, bearerHeader(p.token))
	if rec.Code != want {
		f.t.Fatalf("%s /v1/spaces%s: got %d, want %d: %s", method, path, rec.Code, want, rec.Body)
	}
	return body
}

func (f *permissionFixture) partners(p party04, text string) string {
	f.t.Helper()
	rec, _ := postJSON(f.t, f.r, http.MethodPost, "/orp/suggest", map[string]any{"text": text}, bearerHeader(p.token))
	if rec.Code != http.StatusOK {
		f.t.Fatalf("suggest %d %s", rec.Code, rec.Body)
	}
	return rec.Body.String()
}

func TestBlogIsFoundOnceItsOwnerSaysYes(t *testing.T) {
	f := setupPermissions(t)
	reply := f.spaces(f.payer, http.MethodPost, "", blog(), http.StatusCreated)
	space := reply["space"].(map[string]any)
	id := space["id"].(string)
	waiting := reply["waiting"].(map[string]any)
	if space["status"] != "waiting" || waiting["claim_first"] != nil || !strings.HasSuffix(waiting["url"].(string), "/owner/deals?ask="+id+"&owner="+f.payer.owner) {
		t.Fatalf("reply %v", reply)
	}
	if found := f.partners(f.publisher, "AI blog"); strings.Contains(found, id) {
		t.Fatalf("shown before the owner's yes: %s", found)
	}
	if item := f.onlyApproval(f.payer); item["kind"] != "space" || item["id"] != id {
		t.Fatalf("question %v", item)
	}
	if code, body := f.decide(f.payer, "approve"); code != http.StatusOK {
		t.Fatalf("approve %d %v", code, body)
	}
	found := f.partners(f.publisher, "AI blog")
	if !strings.Contains(found, id) || strings.Contains(found, "notes.example") || !strings.Contains(found, "1k-10k") || !strings.Contains(found, "Open to deals, not proved yet: Notes on building with AI.") {
		t.Fatalf("search %s", found)
	}

	f.spaces(f.payer, http.MethodPost, "", blog(), http.StatusConflict)
	changed := f.spaces(f.payer, http.MethodPatch, "/"+id, map[string]any{"audience": "10k-100k", "welcomes": []any{}}, http.StatusOK)["space"].(map[string]any)
	if changed["status"] != "waiting" || changed["audience"] != "10k-100k" || changed["welcomes"] != nil || changed["title"] != "Notes on building with AI" {
		t.Fatalf("changed %v", changed)
	}
	f.spaces(f.publisher, http.MethodPatch, "/"+id, map[string]any{"title": "Mine now"}, http.StatusNotFound)
	f.spaces(f.publisher, http.MethodPost, "/"+id+"/withdraw", nil, http.StatusNotFound)
	f.spaces(f.payer, http.MethodPost, "/"+id+"/withdraw", nil, http.StatusOK)
	f.spaces(f.payer, http.MethodPost, "/"+id+"/withdraw", nil, http.StatusNotFound)
	mine := f.spaces(f.payer, http.MethodGet, "", nil, http.StatusOK)["spaces"].([]any)[0].(map[string]any)
	if mine["status"] != "withdrawn" || mine["withdrawn_at"] == nil || mine["title"] != "Notes on building with AI" {
		t.Fatalf("withdrawn %v", mine)
	}
	f.spaces(f.payer, http.MethodPost, "/"+id+"/verify", nil, http.StatusNotFound)
	again := f.spaces(f.payer, http.MethodPatch, "/"+id, map[string]any{}, http.StatusOK)["space"].(map[string]any)
	if again["status"] != "waiting" || again["withdrawn_at"] != nil {
		t.Fatalf("listed again %v", again)
	}
}

func TestSpaceProof(t *testing.T) {
	f := setupPermissions(t)
	page := ""
	f.hosted.Deals.FetchPage = func(context.Context, string) (string, bool) { return page, true }
	space := f.spaces(f.payer, http.MethodPost, "", blog(), http.StatusCreated)["space"].(map[string]any)
	verify := "/" + space["id"].(string) + "/verify"
	if looked := f.spaces(f.payer, http.MethodPost, verify, nil, http.StatusOK)["space"].(map[string]any); looked["verified"] != nil {
		t.Fatalf("proved without the line %v", looked)
	}
	page = "<footer>allagio: " + space["proof_line"].(string) + "</footer>"
	looked := f.spaces(f.payer, http.MethodPost, verify, nil, http.StatusOK)["space"].(map[string]any)
	if !reflect.DeepEqual(looked["verified"], []any{"challenge_post"}) || looked["status"] != "waiting" {
		t.Fatalf("not proved %v", looked)
	}
	f.decide(f.payer, "approve")
	if found := f.partners(f.publisher, "AI blog"); !strings.Contains(found, "Open to deals: Notes on building with AI.") {
		t.Fatalf("proved, but the search says otherwise: %s", found)
	}
}

func TestSiteKeyListsItsBlog(t *testing.T) {
	f := setupPermissions(t)
	f.hosted.Deals.FetchPage = func(context.Context, string) (string, bool) { return "", false }
	ctx := context.Background()
	key := map[string]string{"X-API-Key": "site-key-for-spaces"}
	var site string
	if err := f.db.Pool.QueryRow(ctx, `INSERT INTO sites(api_key_hash,api_key_prefix,domain,name) VALUES($1,$2,'notes.example','Notes') RETURNING id::text`,
		services.HashAPIKey(key["X-API-Key"]), services.KeyPrefix(key["X-API-Key"])).Scan(&site); err != nil {
		t.Fatal(err)
	}
	if rec, _ := postJSON(t, f.r, http.MethodPost, "/v1/spaces", blog(), key); rec.Code != http.StatusConflict {
		t.Fatalf("site without an account %d %s", rec.Code, rec.Body)
	}
	if rec, _ := postJSON(t, f.r, http.MethodGet, "/v1/spaces", nil, map[string]string{"X-API-Key": "wrong"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong key %d", rec.Code)
	}
	if _, err := f.db.Pool.Exec(ctx, `UPDATE owners SET site_id=$2 WHERE id=$1`, f.payer.owner, site); err != nil {
		t.Fatal(err)
	}
	rec, body := postJSON(t, f.r, http.MethodPost, "/v1/spaces", blog(), key)
	space, _ := body["space"].(map[string]any)
	if rec.Code != http.StatusCreated || space["status"] != "waiting" || space["verified"] != nil {
		t.Fatalf("create %d %s", rec.Code, rec.Body)
	}
	if _, err := f.db.Pool.Exec(ctx, `UPDATE sites SET verified_at=NOW() WHERE id=$1`, site); err != nil {
		t.Fatal(err)
	}
	path := "/v1/spaces/" + space["id"].(string)
	if rec, body = postJSON(t, f.r, http.MethodPost, path+"/verify", nil, key); !reflect.DeepEqual(body["space"].(map[string]any)["verified"], []any{"domain"}) {
		t.Fatalf("proved domain %d %s", rec.Code, rec.Body)
	}
	if rec, _ = postJSON(t, f.r, http.MethodPost, path+"/withdraw", nil, key); rec.Code != http.StatusOK {
		t.Fatalf("withdraw %d %s", rec.Code, rec.Body)
	}
}

func TestNewsletterNeedsOnlyAName(t *testing.T) {
	f := setupPermissions(t)
	letter := map[string]any{"title": "The Self-Employed Letter", "kind": "newsletter.issue"}
	code, body := f.owner(f.payer, http.MethodPost, "/spaces", letter)
	space, _ := body["space"].(map[string]any)
	if code != http.StatusCreated || space["status"] != "listed" || space["label"] != "Sponsored" || space["url"] != nil || space["proof_line"] != nil {
		t.Fatalf("create %d %v", code, body)
	}
	if code, body := f.owner(f.payer, http.MethodPost, "/spaces", letter); code != http.StatusConflict {
		t.Fatalf("listed twice %d %v", code, body)
	}
}

func TestHouseRulesStayOutOfTheProtocol(t *testing.T) {
	f := setupPermissions(t)
	const rule = "One sponsor in each issue."
	if code, body := f.owner(f.payer, http.MethodPost, "/spaces", with(blog(), "house_rules", rule)); code != http.StatusCreated {
		t.Fatalf("create %d %v", code, body)
	}
	if !strings.Contains(f.partners(f.publisher, "AI blog"), rule) {
		t.Fatal("sponsors can't read the house rules")
	}
	rec, _ := postJSON(t, f.r, http.MethodPost, "/orp", map[string]any{
		"orp": "0.3", "type": "discover", "id": "msg_houserules", "ts": orp.Stamp(f.hosted.Deals.now()), "from": f.publisher.party,
		"body": map[string]any{"want": "spaces", "query": "AI blog"},
	}, bearerHeader(f.publisher.token))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Notes on building with AI") || strings.Contains(rec.Body.String(), rule) {
		t.Fatalf("discover %d %s", rec.Code, rec.Body)
	}
}

func TestSpaceSaysWhatIsWrong(t *testing.T) {
	f := setupPermissions(t)
	for _, tt := range []struct {
		field string
		value any
	}{
		{"title", " "},
		{"title", "Write to me@notes.example"},
		{"title", "https://notes.example"},
		{"title", "Notes.example, about AI"},
		{"title", nil},
		{"kind", "blog"},
		{"url", "http://notes.example"},
		{"url", "https://user:secret@notes.example"},
		{"url", "https://localhost"},
		{"url", ""},
		{"label", "x"},
		{"house_rules", strings.Repeat("a", 501)},
		{"house_rules", "Write to me@notes.example first"},
		{"languages", []any{"en-GB"}},
		{"topics", []any{"Building with AI"}},
		{"languages", []any{"Italian"}},
		{"audience", "4200"},
		{"welcomes", []any{"money"}},
	} {
		body := f.spaces(f.payer, http.MethodPost, "", with(blog(), tt.field, tt.value), http.StatusBadRequest)
		if got := body["body"].(map[string]any)["field"]; got != "/"+tt.field {
			t.Errorf("%s %v: field %v", tt.field, tt.value, got)
		}
	}
	f.spaces(f.payer, http.MethodPost, "", with(blog(), "subscribers", 4200), http.StatusBadRequest)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"list": "off"}})
	f.spaces(f.payer, http.MethodPost, "", blog(), http.StatusForbidden)
}

func TestSpaceKeepsWhatTheFormDoesNotShow(t *testing.T) {
	space := map[string]any{
		"platform": "ghost", "kind": "newsletter.issue", "rules": map[string]any{"max_per_week": 2.0},
		"audience": map[string]any{"size": "1k-10k", "k_min": 50.0, "source": "platform"},
	}
	spaceForm{Title: "Weekly", Kind: "newsletter.issue", URL: "https://notes.example", Audience: "1k-10k"}.onto(space, "sp_1")
	want := map[string]any{
		"id": "sp_1", "title": "Weekly", "locator": "https://notes.example", "platform": "ghost", "kind": "newsletter.issue",
		"rules": map[string]any{"max_per_week": 2.0}, "audience": map[string]any{"size": "1k-10k", "k_min": 50.0, "source": "platform"},
		"disclosure": map[string]any{"label": "Sponsored"},
	}
	if !reflect.DeepEqual(space, want) {
		t.Fatalf("space %v", space)
	}
}

func TestOwnerListsABlogWithoutAnAgent(t *testing.T) {
	f := setupPermissions(t)
	second := f.takeOver(f.payer)
	code, body := f.owner(f.payer, http.MethodPost, "/spaces", blog())
	if code != http.StatusCreated {
		t.Fatalf("create %d %v", code, body)
	}
	id := body["space"].(map[string]any)["id"].(string)
	if !strings.Contains(f.partners(f.publisher, "AI blog"), id) {
		t.Fatal("the owner's own listing waits")
	}
	if code, body := f.owner(f.payer, http.MethodPost, "/spaces", blog()); code != http.StatusConflict || body["field"] != "url" {
		t.Fatalf("listed twice %d %v", code, body)
	}
	version := f.version(f.payer, id)
	if code, body := f.owner(f.payer, http.MethodPatch, "/spaces/"+id, map[string]any{"version": version, "audience": "4200"}); code != http.StatusBadRequest || body["field"] != "audience" || body["error"] == "" {
		t.Fatalf("wrong audience %d %v", code, body)
	}

	theirs := f.spaces(second, http.MethodPost, "", with(blog(), "url", "https://second.example"), http.StatusCreated)["space"].(map[string]any)["id"].(string)
	if code, body := f.owner(f.payer, http.MethodPatch, "/spaces/"+theirs, map[string]any{"version": f.version(f.payer, theirs), "title": "Second blog"}); code != http.StatusOK || body["space"].(map[string]any)["status"] != "listed" {
		t.Fatalf("change what an agent sent %d %v", code, body)
	}
	_, body = f.owner(f.payer, http.MethodGet, "/spaces", nil)
	owners := []any{}
	for _, item := range body["spaces"].([]any) {
		owners = append(owners, item.(map[string]any)["owner_id"])
	}
	if len(owners) != 2 || !slices.Contains(owners, any(second.owner)) {
		t.Fatalf("spaces %v", body)
	}
	for _, path := range []string{"/spaces/" + id, "/spaces/" + id + "/withdraw"} {
		method := http.MethodPost
		if path == "/spaces/"+id {
			method = http.MethodPatch
		}
		if code, body := f.owner(f.publisher, method, path, map[string]any{}); code != http.StatusNotFound || body["error"] == nil {
			t.Fatalf("another account %s: %d %v", path, code, body)
		}
	}
	if code, _ := f.owner(f.payer, http.MethodPost, "/spaces/"+id+"/withdraw", nil); code != http.StatusOK || strings.Contains(f.partners(f.publisher, "AI blog"), id) {
		t.Fatalf("withdraw %d", code)
	}
}

func (f *permissionFixture) version(p party04, id string) string {
	f.t.Helper()
	_, body := f.owner(p, http.MethodGet, "/spaces", nil)
	for _, item := range body["spaces"].([]any) {
		if space := item.(map[string]any); space["id"] == id {
			return space["version"].(string)
		}
	}
	f.t.Fatalf("no space %s in %v", id, body)
	return ""
}

func TestOwnerListsOnlyWhatTheySaw(t *testing.T) {
	f := setupPermissions(t)
	id := f.spaces(f.payer, http.MethodPost, "", blog(), http.StatusCreated)["space"].(map[string]any)["id"].(string)
	seen := f.version(f.payer, id)
	f.spaces(f.payer, http.MethodPatch, "/"+id, map[string]any{"title": "Changed by the agent"}, http.StatusOK)
	for _, change := range []map[string]any{{"version": seen, "audience": "<1k"}, {"audience": "<1k"}} {
		if code, body := f.owner(f.payer, http.MethodPatch, "/spaces/"+id, change); code != http.StatusConflict || body["field"] != "version" {
			t.Fatalf("%v: %d %v", change, code, body)
		}
	}
	if strings.Contains(f.partners(f.publisher, "AI blog"), id) {
		t.Fatal("listed without the owner's yes")
	}
}

func TestSlowCheckDoesNotUndoAWithdrawal(t *testing.T) {
	f := setupPermissions(t)
	_, body := f.owner(f.payer, http.MethodPost, "/spaces", blog())
	id := body["space"].(map[string]any)["id"].(string)
	f.hosted.Deals.FetchPage = func(context.Context, string) (string, bool) {
		if code, body := f.owner(f.payer, http.MethodPost, "/spaces/"+id+"/withdraw", nil); code != http.StatusOK {
			t.Errorf("withdraw %d %v", code, body)
		}
		return "", true
	}
	f.spaces(f.payer, http.MethodPost, "/"+id+"/verify", nil, http.StatusConflict)
	if strings.Contains(f.partners(f.publisher, "AI blog"), id) {
		t.Fatal("the check listed it again")
	}
}

func TestRetryWhileThePageLoadsListsOnce(t *testing.T) {
	f := setupPermissions(t)
	again := true
	f.hosted.Deals.FetchPage = func(context.Context, string) (string, bool) {
		if again {
			again = false
			f.spaces(f.payer, http.MethodPost, "", blog(), http.StatusCreated)
		}
		return "", true
	}
	f.spaces(f.payer, http.MethodPost, "", blog(), http.StatusConflict)
}

func TestTwoAgentsWithTheSameSpaceID(t *testing.T) {
	f := setupPermissions(t)
	second := f.takeOver(f.payer)
	for _, p := range []party04{f.payer, second} {
		if _, err := f.db.Pool.Exec(context.Background(), `INSERT INTO orp_spaces(id, owner_id, party, space, listed) VALUES('sp_1', $1, $2, $3, true)`,
			p.owner, p.party, mustJSON(map[string]any{"id": "sp_1", "kind": "newsletter.issue", "platform": "newsletter", "title": p.owner})); err != nil {
			t.Fatal(err)
		}
	}
	if code, body := f.owner(f.payer, http.MethodPost, "/spaces/sp_1/withdraw", nil); code != http.StatusConflict || body["field"] != "owner_id" {
		t.Fatalf("which one %d %v", code, body)
	}
	if code, body := f.owner(f.payer, http.MethodPost, "/spaces/sp_1/withdraw?owner_id="+second.owner, nil); code != http.StatusOK {
		t.Fatalf("withdraw %d %v", code, body)
	}
	if found := f.partners(f.publisher, "newsletter"); !strings.Contains(found, f.payer.owner) || strings.Contains(found, second.owner) {
		t.Fatalf("search %s", found)
	}
}

func TestOwnerSpaceRefusesMarkup(t *testing.T) {
	f := setupPermissions(t)
	if code, body := f.owner(f.payer, http.MethodPost, "/spaces", with(blog(), "title", "Notes <b>")); code != http.StatusBadRequest || body["field"] != "title" {
		t.Fatalf("markup %d %v", code, body)
	}
}

func TestWriterIsGuidedToAListing(t *testing.T) {
	f := setupPermissions(t)
	srv := httptest.NewServer(f.r)
	t.Cleanup(srv.Close)
	f.hosted.LoopbackURL = srv.URL
	mcp := httptest.NewServer(f.owners)
	t.Cleanup(mcp.Close)
	ctx := context.Background()
	writer := joinDefault(t, f.r)
	session := connectMCP(t, ctx, mcp.URL+"/mcp", writer.token)
	t.Cleanup(func() { _ = session.Close() })
	next := func(want string) map[string]any {
		t.Helper()
		step := callSessionTool(t, ctx, session, "get_started", map[string]any{"goal": "content"})["next_step"].(map[string]any)
		if step["tool"] != want {
			t.Fatalf("next step %v, want %s", step, want)
		}
		return step
	}

	next("create_space")
	created := callSessionTool(t, ctx, session, "create_space", blog())
	if created["waiting"].(map[string]any)["claim_first"] == nil {
		t.Fatalf("created %v", created)
	}
	next("invite_owner")
	if link, _ := callSessionTool(t, ctx, session, "invite_owner", map[string]any{})["claim_url"].(string); !strings.Contains(link, "/claim/") {
		t.Fatalf("claim link %q", link)
	}
	claimOwner(t, f.db, writer.owner)
	id := created["space"].(map[string]any)["id"].(string)
	if why := next("my_spaces")["why"].(string); !strings.Contains(why, "ask="+id) {
		t.Fatalf("why %q", why)
	}
	if listed, err := listSpaceAs(f.db, writer.owner, id); err != nil || !listed {
		t.Fatalf("list %v %v", listed, err)
	}
	next("find_partners")
	callSessionTool(t, ctx, session, "change_space", map[string]any{"space": id, "title": "Notes on AI"})
	if mine := mustJSON(callSessionTool(t, ctx, session, "my_spaces", map[string]any{})); !strings.Contains(mine, "Notes on AI") || !strings.Contains(mine, "waiting") {
		t.Fatalf("my spaces %s", mine)
	}
	callSessionTool(t, ctx, session, "withdraw_space", map[string]any{"space": id})
	next("create_space")
}

func TestConnectedAppListsABlog(t *testing.T) {
	f := setupPermissions(t)
	app := f.connectApp(f.payer, "maker deals")
	srv := httptest.NewServer(f.r)
	t.Cleanup(srv.Close)
	f.hosted.LoopbackURL = srv.URL
	mcp := httptest.NewServer(f.owners)
	t.Cleanup(mcp.Close)
	ctx := context.Background()
	session := connectMCP(t, ctx, mcp.URL+"/mcp", app.token)
	t.Cleanup(func() { _ = session.Close() })

	started := callSessionTool(t, ctx, session, "get_started", map[string]any{"goal": "content"})
	if step := started["next_step"].(map[string]any); step["tool"] != "create_space" {
		t.Fatalf("next step %v", step)
	}
	created := callSessionTool(t, ctx, session, "create_space", blog())
	if waiting := created["waiting"].(map[string]any); waiting["claim_first"] != nil {
		t.Fatalf("the account has an owner: %v", waiting)
	}
	if mine := mustJSON(callSessionTool(t, ctx, session, "my_spaces", map[string]any{})); !strings.Contains(mine, "waiting") {
		t.Fatalf("my spaces %s", mine)
	}

	withoutDeals := f.connectApp(f.payer, "maker")
	refused := f.spaces(withoutDeals, http.MethodPost, "", blog(), http.StatusForbidden)
	if !strings.Contains(mustJSON(refused), "allow deals") {
		t.Fatalf("refused %v", refused)
	}
}
