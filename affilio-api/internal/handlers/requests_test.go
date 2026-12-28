package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func lookingFor(title string) map[string]any {
	return map[string]any{
		"title": title, "looking_for": "A mention in an article about cooking at home.", "gives": "A fixed fee, or a free year of the app.",
		"space_kinds": []any{"web.article"}, "topics": []any{"food.recipes"}, "price": usd(8000),
	}
}

func placementAnswer() map[string]any {
	terms := testTerms()
	terms["obligations"] = []any{
		map[string]any{"id": "place", "by": "offerer", "action": "place", "destination": "https://product.example/start", "space": map[string]any{"kinds": []any{"web.article"}}, "proof": []any{"link"}},
		map[string]any{"id": "pay", "by": "acceptor", "action": "pay", "per": "deal", "amount": usd(8000), "after": "place"},
	}
	return terms
}

func (f *permissionFixture) request(p party04, method, path string, payload any, want int) map[string]any {
	f.t.Helper()
	rec, body := postJSON(f.t, f.r, method, "/v1/requests"+path, payload, bearerHeader(p.token))
	if rec.Code != want {
		f.t.Fatalf("%s /v1/requests%s: got %d, want %d: %s", method, path, rec.Code, want, rec.Body)
	}
	return body
}

func (f *permissionFixture) listed(p party04, title string) string {
	f.t.Helper()
	f.listAlone(p)
	return f.listRequest(p, title)
}

func (f *permissionFixture) listAlone(p party04) {
	f.t.Helper()
	f.permit(p, map[string]any{"steps": map[string]any{"list": "auto", "publish": "auto"}})
}

func (f *permissionFixture) listRequest(p party04, title string) string {
	f.t.Helper()
	reply := f.request(p, http.MethodPost, "", lookingFor(title), http.StatusCreated)
	if reply["status"] != "listed" {
		f.t.Fatalf("not listed: %v", reply)
	}
	return reply["id"].(string)
}

func (f *permissionFixture) found(p party04) []any {
	f.t.Helper()
	items, _ := f.request(p, http.MethodGet, "?text=cooking+blog", nil, http.StatusOK)["requests"].([]any)
	return items
}

func (f *permissionFixture) expire(id string) {
	f.t.Helper()
	if _, err := f.db.Pool.Exec(context.Background(), `UPDATE requests SET expires_at='2020-01-01' WHERE id=$1`, id); err != nil {
		f.t.Fatal(err)
	}
}

func TestRequestWaitsForItsOwner(t *testing.T) {
	f := setupPermissions(t)
	reply := f.request(f.payer, http.MethodPost, "", lookingFor("Blog mention for a recipe app"), http.StatusCreated)
	if reply["status"] != "waiting" || len(f.found(f.publisher)) != 0 {
		t.Fatalf("listed without the owner: %v", reply)
	}
	item := f.onlyApproval(f.payer)
	if item["kind"] != "request" || item["step"] != "list" || item["title"] != "Blog mention for a recipe app" {
		t.Fatalf("question %v", item)
	}
	if code, body := f.decide(f.payer, "approve"); code != http.StatusOK {
		t.Fatalf("approve %d %v", code, body)
	}
	items := f.found(f.publisher)
	if len(items) != 1 {
		t.Fatalf("found %v", items)
	}
	card := items[0].(map[string]any)
	pitch, _ := card["pitch"].(string)
	if card["request"].(map[string]any)["id"] != reply["id"] || card["offer"] != nil || !strings.HasPrefix(pitch, "Request, not an offer: ") {
		t.Fatalf("card %v", card)
	}

	f.expire(reply["id"].(string))
	if len(f.found(f.publisher)) != 0 {
		t.Fatal("an expired request is still shown")
	}
	if renewed := f.request(f.payer, http.MethodPost, "/"+reply["id"].(string)+"/renew", nil, http.StatusOK); renewed["status"] != "waiting" {
		t.Fatalf("renewed without the owner: %v", renewed)
	}
	if code, body := f.decide(f.payer, "decline"); code != http.StatusOK {
		t.Fatalf("decline %d %v", code, body)
	}
	if mine := f.request(f.payer, http.MethodGet, "/mine", nil, http.StatusOK)["requests"].([]any); len(mine) != 0 {
		t.Fatalf("a refused request is still open: %v", mine)
	}
}

func TestRefusedRenewalKeepsTheListing(t *testing.T) {
	f := setupPermissions(t)
	id := f.listed(f.payer, "Blog mention for a recipe app")
	f.permit(f.payer, map[string]any{"steps": map[string]any{"list": "ask"}})
	f.request(f.payer, http.MethodPost, "/"+id+"/renew", nil, http.StatusOK)
	if code, body := f.decide(f.payer, "decline"); code != http.StatusOK || len(f.found(f.publisher)) != 1 {
		t.Fatalf("decline %d %v", code, body)
	}
}

func TestRequestAnswersCanBeCompared(t *testing.T) {
	f := setupPermissions(t)
	id := f.listed(f.payer, "Blog mention for a recipe app")
	second := joinAuto(t, f.db, f.r)
	answer := map[string]any{"terms": placementAnswer(), "note": "I write about pasta."}
	first := f.request(f.publisher, http.MethodPost, "/"+id+"/answers", answer, http.StatusOK)
	f.request(second, http.MethodPost, "/"+id+"/answers", answer, http.StatusOK)
	if refused := f.request(f.publisher, http.MethodPost, "/"+id+"/answers", answer, http.StatusConflict); !strings.Contains(mustJSON(refused), "open answer") {
		t.Fatalf("second answer %v", refused)
	}
	mine := f.request(f.payer, http.MethodGet, "/mine", nil, http.StatusOK)["requests"].([]any)
	answers := mine[0].(map[string]any)["answers"].([]any)
	if len(answers) != 2 || answers[0].(map[string]any)["deal"] != first["deal"] || answers[0].(map[string]any)["state"] != "proposed" {
		t.Fatalf("answers %v", answers)
	}
	if code, _ := f.send(second, "0.3", "accept", "", map[string]any{"offer": id, "terms_hash": docBody(t, first)["terms_hash"]}); code != http.StatusNotFound {
		t.Fatalf("a request was accepted: %d", code)
	}
	hash := docBody(t, first)["terms_hash"]
	if code, body := f.send(f.payer, "0.3", "accept", first["deal"].(string), map[string]any{"terms_hash": hash}); code != http.StatusOK {
		t.Fatalf("choose %d %v", code, body)
	}
	if code, body := f.send(f.payer, "0.3", "decline", answers[1].(map[string]any)["deal"].(string), map[string]any{}); code != http.StatusOK {
		t.Fatalf("refuse %d %v", code, body)
	}
	f.request(second, http.MethodPost, "/"+id+"/answers", answer, http.StatusOK)
	f.request(f.publisher, http.MethodPost, "/"+id+"/close", nil, http.StatusNotFound)
	f.request(f.payer, http.MethodPost, "/"+id+"/close", nil, http.StatusOK)
	f.request(joinAuto(t, f.db, f.r), http.MethodPost, "/"+id+"/answers", answer, http.StatusNotFound)
}

func TestHeldAnswerStaysAnAnswer(t *testing.T) {
	f := setupPermissions(t)
	id := f.listed(f.payer, "Blog mention for a recipe app")
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"propose": "ask"}})
	f.request(f.publisher, http.MethodPost, "/"+id+"/answers", map[string]any{"terms": placementAnswer()}, http.StatusForbidden)
	if code, body := f.decide(f.publisher, "approve"); code != http.StatusOK {
		t.Fatalf("send %d %v", code, body)
	}
	if countRows(t, f.db, `SELECT COUNT(*) FROM orp_deals WHERE request_id IS NOT NULL`) != 1 {
		t.Fatal("the answer lost its request")
	}
}

func TestAccountHasThreeOpenRequests(t *testing.T) {
	f := setupPermissions(t)
	second := f.takeOver(f.payer)
	first := f.listed(f.payer, "One")
	f.listed(f.payer, "Two")
	f.listRequest(second, "Three")
	if refused := f.request(second, http.MethodPost, "", lookingFor("Four"), http.StatusConflict); !strings.Contains(mustJSON(refused), "3 open requests") {
		t.Fatalf("fourth request %v", refused)
	}
	if len(f.found(second)) != 0 || len(f.found(f.publisher)) != 3 {
		t.Fatal("an account must not find its own requests, and others must")
	}
	f.request(second, http.MethodPost, "/"+first+"/answers", map[string]any{"terms": placementAnswer()}, http.StatusForbidden)
	f.expire(first)
	f.listRequest(second, "Four")
	f.request(f.payer, http.MethodPost, "/"+first+"/renew", nil, http.StatusConflict)
}

func TestRequestRefusesContactDetails(t *testing.T) {
	f := setupPermissions(t)
	for field, value := range map[string]any{
		"title": "Write to me@example.com", "looking_for": "See https://example.com for more", "gives": "Ask @victor",
		"space_kinds": []any{"blog"}, "topics": []any{"Not a topic"}, "price": map[string]any{"amount_minor": 0, "currency": "EUR"}, "max_price": 5,
	} {
		body := lookingFor("Blog mention for a recipe app")
		body[field] = value
		f.request(f.payer, http.MethodPost, "", body, http.StatusBadRequest)
	}
	f.request(f.payer, http.MethodPost, "", lookingFor("Call +15555550100"), http.StatusBadRequest)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"list": "off"}})
	f.request(f.payer, http.MethodPost, "", lookingFor("Blog mention for a recipe app"), http.StatusForbidden)
}

func (f *permissionFixture) ownerRequests(p party04) []map[string]any {
	f.t.Helper()
	code, body := f.owner(p, http.MethodGet, "/requests", nil)
	if code != http.StatusOK {
		f.t.Fatalf("requests %d %v", code, body)
	}
	var out []map[string]any
	for _, item := range body["requests"].([]any) {
		out = append(out, item.(map[string]any))
	}
	return out
}

func TestOwnerSeesRequestsWithTheirAnswers(t *testing.T) {
	f := setupPermissions(t)
	second := f.takeOver(f.payer)
	stopped := f.listed(f.payer, "One")
	f.listed(f.payer, "Two")
	answered := f.listRequest(second, "Three")
	answer := f.request(f.publisher, http.MethodPost, "/"+answered+"/answers", map[string]any{"terms": placementAnswer()}, http.StatusOK)
	f.expire(stopped)

	seen := f.ownerRequests(f.payer)
	if len(seen) != 3 || seen[2]["id"] != stopped || seen[2]["status"] != "expired" {
		t.Fatalf("requests %v", seen)
	}
	for _, request := range seen {
		answers := request["answers"].([]any)
		if request["id"] != answered {
			if len(answers) != 0 {
				t.Fatalf("answers of another request: %v", request)
			}
			continue
		}
		if request["owner_id"] != second.owner || len(answers) != 1 {
			t.Fatalf("answered request %v", request)
		}
		deal := answers[0].(map[string]any)
		if deal["id"] != answer["deal"] || deal["side"] != "customers" || deal["pay"] == nil {
			t.Fatalf("answer %v", deal)
		}
	}
	if others := f.ownerRequests(f.publisher); len(others) != 0 {
		t.Fatalf("another account sees %v", others)
	}
}

func TestOwnerRenewsAndClosesRequests(t *testing.T) {
	f := setupPermissions(t)
	second := f.takeOver(f.payer)
	f.listAlone(f.payer)
	stopped := f.listRequest(second, "One")
	f.permit(f.payer, map[string]any{"steps": map[string]any{"list": "ask"}})
	f.expire(stopped)
	change := func(p party04, id, action string, want int) {
		t.Helper()
		if code, body := f.owner(p, http.MethodPost, "/requests/"+id+"/"+action, nil); code != want {
			t.Fatalf("%s: got %d, want %d: %v", action, code, want, body)
		}
	}
	change(f.publisher, stopped, "renew", http.StatusNotFound)
	change(f.payer, stopped, "renew", http.StatusOK)
	if len(f.found(f.publisher)) != 1 || len(f.approvals(f.payer)) != 0 {
		t.Fatal("the owner's own renewal must show the request at once")
	}
	f.expire(stopped)
	f.listAlone(f.payer)
	for _, title := range []string{"Two", "Three", "Four"} {
		f.listRequest(f.payer, title)
	}
	change(f.payer, stopped, "renew", http.StatusConflict)
	change(f.publisher, stopped, "close", http.StatusNotFound)
	change(f.payer, stopped, "close", http.StatusOK)
	change(f.payer, stopped, "close", http.StatusNotFound)
	if seen := f.ownerRequests(f.payer); len(seen) != 3 {
		t.Fatalf("a closed request is still listed: %v", seen)
	}
}

func TestMCPSearchShowsRequests(t *testing.T) {
	f := setupPermissions(t)
	srv := httptest.NewServer(f.r)
	t.Cleanup(srv.Close)
	f.hosted.LoopbackURL = srv.URL
	mcp := httptest.NewServer(f.owners)
	t.Cleanup(mcp.Close)
	ctx := context.Background()
	f.listAlone(f.payer)
	buyer := connectMCP(t, ctx, mcp.URL+"/mcp", f.payer.token)
	writer := connectMCP(t, ctx, mcp.URL+"/mcp", f.publisher.token)
	t.Cleanup(func() { _, _ = buyer.Close(), writer.Close() })

	id, _ := callSessionTool(t, ctx, buyer, "create_request", lookingFor("Blog mention for a recipe app"))["id"].(string)
	found := callSessionTool(t, ctx, writer, "find_partners", map[string]any{"text": "cooking blog"})
	if requests, _ := found["requests"].([]any); len(requests) != 1 || !strings.Contains(mustJSON(found), id) {
		t.Fatalf("find_partners %v", found)
	}
	answer := callSessionTool(t, ctx, writer, "answer_request", map[string]any{"request": id, "terms": placementAnswer()})
	mine := callSessionTool(t, ctx, buyer, "my_requests", map[string]any{})
	if deal, _ := answer["deal"].(string); deal == "" || !strings.Contains(mustJSON(mine), deal) {
		t.Fatalf("answer %v, mine %v", answer, mine)
	}
	callSessionTool(t, ctx, buyer, "renew_request", map[string]any{"request": id})
	callSessionTool(t, ctx, buyer, "close_request", map[string]any{"request": id})
}

func TestAnyoneReadsAListedRequest(t *testing.T) {
	f := setupPermissions(t)
	id := f.listed(f.payer, "Books & recipes")
	read := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		f.r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	page := func() (string, int) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/marketplace/"+id, nil)
		return f.hosted.marketOfferBlock(c, id)
	}
	rec := read("/v1/requests/" + id)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "expires_at") || strings.Contains(rec.Body.String(), "waiting") {
		t.Fatalf("read %d %s", rec.Code, rec.Body)
	}
	if html, code := page(); code != http.StatusOK || !strings.Contains(html, "Books &amp; recipes") || !strings.Contains(html, "Request, not an offer") {
		t.Fatalf("page %d %s", code, html)
	}
	f.expire(id)
	if rec := read("/v1/requests/" + id); rec.Code != http.StatusNotFound {
		t.Fatalf("an expired request is still read: %d", rec.Code)
	}
	if _, code := page(); code != http.StatusNotFound {
		t.Fatalf("an expired request still has a page: %d", code)
	}
}
