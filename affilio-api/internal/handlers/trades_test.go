package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const mentionPage = "https://blog.example/best-tools"

// tradeFixture has a payer who owns an app with a slot and a publisher who
// owns a blog. The host clock only moves when a test moves it.
type tradeFixture struct {
	*permissionFixture
	host   *ORPHost
	clock  time.Time
	page   string
	status int
	slot   string
}

func setupTrades(t *testing.T) *tradeFixture {
	t.Helper()
	f := &tradeFixture{permissionFixture: setupPermissions(t), clock: time.Now().UTC().Truncate(time.Second), status: http.StatusOK}
	f.page = `<p>Affiliate link</p><a rel="sponsored" href="https://app.example/start">The app</a>`
	f.host = f.hosted.Deals
	f.host.Now = func() time.Time { return f.clock }
	f.host.FetchProof = f.fetch
	f.now = f.host.Now
	auto := map[string]any{"steps": map[string]any{"list": "auto", "publish": "auto", "accept": "auto"}}
	f.permit(f.payer, auto)
	f.permit(f.publisher, auto)
	f.putPlace(f.payer, "app", "app.slot", "https://app.example/")
	f.putPlace(f.publisher, "blog", "blog.article", "https://blog.example/")
	f.slot = f.slots(f.payer)[0]["id"].(string)
	return f
}

func (f *tradeFixture) fetch(context.Context, string) (string, int, bool) {
	return f.page, f.status, f.status == http.StatusOK
}

func (f *tradeFixture) putPlace(p party04, id, kind, locator string) {
	f.t.Helper()
	code, body := f.send(p, "0.3", "space", "", map[string]any{"action": "put", "space": map[string]any{
		"id": id, "kind": kind, "platform": "web", "title": "Example " + id, "locator": locator, "topics": []any{"software.productivity"},
	}})
	if code != http.StatusOK || docBody(f.t, body)["status"] != "listed" {
		f.t.Fatalf("list %s: %d %v", id, code, body)
	}
}

func (f *tradeFixture) slots(p party04) []map[string]any {
	f.t.Helper()
	code, body := f.owner(p, http.MethodGet, "/slots", nil)
	if code != http.StatusOK {
		f.t.Fatalf("slots: %d %v", code, body)
	}
	var out []map[string]any
	for _, item := range body["slots"].([]any) {
		out = append(out, item.(map[string]any))
	}
	return out
}

func slotPlace(id, copy, due string) map[string]any {
	return map[string]any{
		"id": id, "action": "place", "by": "offerer", "space": map[string]any{"id": "app", "kinds": []any{"app.slot"}},
		"content": map[string]any{"direct": true, "copy": copy}, "destination": "https://blog.example/" + id,
		"due": due, "keep": "P15D", "proof": []any{"platform_check"},
	}
}

func tradeTerms() map[string]any {
	return map[string]any{
		"title": "Two articles for one mention", "kind": "sponsored",
		"disclosure": map[string]any{"label": "Affiliate link", "lang": "en"},
		"obligations": []any{
			slotPlace("first", "First article\nWhat it says", "P3D"),
			slotPlace("second", "Second article", "P3D"),
			map[string]any{
				"id": "mention", "action": "place", "by": "acceptor", "space": map[string]any{"id": "blog"},
				"content": map[string]any{"direct": true}, "destination": "https://app.example/start",
				"due": "P7D", "keep": "P30D", "proof": []any{"proof_url"},
			},
		},
	}
}

func placeIn(terms map[string]any, i int) map[string]any {
	return terms["obligations"].([]any)[i].(map[string]any)
}

func (f *tradeFixture) approve(p party04) {
	f.t.Helper()
	item := f.onlyApproval(p)
	if code, body := f.owner(p, http.MethodPost, "/approvals/"+item["id"].(string)+"/approve", map[string]any{"terms_hash": item["terms_hash"]}); code != http.StatusOK {
		f.t.Fatalf("approve: %d %v", code, body)
	}
}

func (f *tradeFixture) propose03(terms map[string]any) (id, hash string) {
	f.t.Helper()
	code, body := f.propose(terms)
	if code != http.StatusOK {
		f.t.Fatalf("propose: %d %v", code, body)
	}
	id, _ = body["deal"].(string)
	hash, _ = docBody(f.t, body)["terms_hash"].(string)
	return id, hash
}

func (f *tradeFixture) start() string {
	f.t.Helper()
	id, hash := f.propose03(tradeTerms())
	f.accept(id, hash)
	f.approve(f.publisher)
	f.approve(f.payer)
	if state := dealState(f.t, f.db, id); state != "active" {
		f.t.Fatalf("the trade did not start: %s", state)
	}
	return id
}

func (f *tradeFixture) later(d time.Duration) { f.clock = f.clock.Add(d) }

func days(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

func (f *tradeFixture) sweep() {
	f.t.Helper()
	if _, err := SweepORPOutcomes(context.Background(), f.db, f.host.Entry.BaseURL, f.clock, f.fetch); err != nil {
		f.t.Fatal(err)
	}
}

func (f *tradeFixture) visit(method, path, origin string) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh) Safari/605.1.15")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	f.r.ServeHTTP(rec, req)
	if cookie := rec.Header().Get("Set-Cookie"); cookie != "" {
		f.t.Fatalf("a slot set a cookie: %s", cookie)
	}
	return rec
}

// card is what the slot shows, or nil when it is empty.
func (f *tradeFixture) card() map[string]any {
	f.t.Helper()
	rec := f.visit(http.MethodGet, "/slots/"+f.slot, "https://app.example")
	if rec.Code == http.StatusNoContent {
		return nil
	}
	body, err := decodeObject(rec.Body.Bytes())
	if err != nil || rec.Code != http.StatusOK {
		f.t.Fatalf("card: %d %s", rec.Code, rec.Body.String())
	}
	return body
}

func pathOf(address any) string {
	return strings.TrimPrefix(address.(string), "http://127.0.0.1:8080")
}

func (f *tradeFixture) see() {
	f.t.Helper()
	card := f.card()
	if card == nil {
		f.t.Fatal("the slot is empty")
	}
	if rec := f.visit(http.MethodPost, pathOf(card["seen_url"]), "https://app.example"); rec.Code != http.StatusNoContent {
		f.t.Fatalf("seen: %d", rec.Code)
	}
}

func (f *tradeFixture) mention(deal string) (int, map[string]any) {
	f.t.Helper()
	return f.send(f.publisher, "0.3", "execute", deal, map[string]any{"obligation": "mention", "proof_url": mentionPage})
}

func (f *tradeFixture) view(p party04, id string) map[string]any {
	f.t.Helper()
	code, body := f.owner(p, http.MethodGet, "/trades/"+id, nil)
	if code != http.StatusOK {
		f.t.Fatalf("trade: %d %v", code, body)
	}
	return body
}

func placement(view map[string]any, side string, i int) map[string]any {
	return view[side].(map[string]any)["placements"].([]any)[i].(map[string]any)
}

func (f *tradeFixture) act(p party04, id, action string, payload any) (int, map[string]any) {
	f.t.Helper()
	return f.owner(p, http.MethodPost, "/trades/"+id+"/"+action, payload)
}

func (f *tradeFixture) must(p party04, id, action string, payload any) map[string]any {
	f.t.Helper()
	code, body := f.act(p, id, action, payload)
	if code != http.StatusOK {
		f.t.Fatalf("%s: %d %v", action, code, body)
	}
	return body
}

func moment(t *testing.T, v any) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, str(v))
	if err != nil {
		t.Fatalf("not a time: %v", v)
	}
	return at
}

func wantActions(t *testing.T, view map[string]any, want ...string) {
	t.Helper()
	if got := stringList(view["actions"]); !slices.Equal(got, want) {
		t.Fatalf("actions %v, want %v", got, want)
	}
}

func TestTradeRunsFromProposalToCompletion(t *testing.T) {
	f := setupTrades(t)
	id, hash := f.propose03(tradeTerms())
	if view := f.view(f.publisher, id); view["state"] != "waiting" || view["you"].(map[string]any)["gives"] != "mention" || view["partner"].(map[string]any)["gives"] != "slot" {
		t.Fatalf("proposed trade: %v", view)
	}
	f.accept(id, hash)
	if code := f.activate(f.payer, id); code != http.StatusForbidden {
		t.Fatalf("a first trade started without its owners: %d", code)
	}
	f.approve(f.publisher)
	if state := dealState(t, f.db, id); state == "active" {
		t.Fatal("one owner started a first trade for both")
	}
	f.approve(f.payer)

	card := f.card()
	if card["title"] != "First article" || card["text"] != "What it says" || !strings.HasPrefix(str(card["label"]), "Advertising") {
		t.Fatalf("card: %v", card)
	}
	f.see()
	if row := obligationRow(t, f.db, id, "first"); row["state"] != "verified" || row["method"] != "platform_check" {
		t.Fatalf("a shown card was not proved: %v", row)
	}
	if code, body := f.mention(id); code != http.StatusOK || obligationRow(t, f.db, id, "mention")["state"] != "verified" {
		t.Fatalf("mention: %d %v", code, body)
	}
	view := f.view(f.payer, id)
	if view["state"] != "running" || placement(view, "you", 0)["state"] != "live" || placement(view, "you", 1)["state"] != "planned" || placement(view, "partner", 0)["state"] != "live" {
		t.Fatalf("running trade: %v", view)
	}
	wantActions(t, view, "end")
	if showing := f.slots(f.payer)[0]["showing"].(map[string]any); showing["deal_id"] != id || showing["title"] != "First article" {
		t.Fatalf("showing: %v", showing)
	}

	f.later(days(15) + time.Minute)
	if card := f.card(); card["title"] != "Second article" {
		t.Fatalf("the second article did not follow: %v", card)
	}
	f.see()
	f.sweep()
	f.later(days(15) + time.Minute)
	if card := f.card(); card != nil {
		t.Fatalf("the slot kept a finished card: %v", card)
	}
	f.sweep()
	f.sweep()
	if state := dealState(t, f.db, id); state != "completed" {
		t.Fatalf("finished trade is %s: %v", state, f.view(f.payer, id))
	}
	view = f.view(f.payer, id)
	if view["state"] != "ended" || view["ended_at"] == nil {
		t.Fatalf("ended trade: %v", view)
	}
	wantActions(t, view)

	id, hash = f.propose03(tradeTerms())
	f.accept(id, hash)
	if code := f.activate(f.payer, id); code != http.StatusOK || dealState(t, f.db, id) != "active" {
		t.Fatalf("agents could not start a second trade the owners allow: %d", code)
	}
}

func TestTradeTermsThatCannotRunAreRefused(t *testing.T) {
	f := setupTrades(t)
	for _, tc := range []struct {
		name, field string
		change      func(map[string]any)
	}{
		{"no deadline", "/terms/obligations/0/due", func(m map[string]any) { delete(placeIn(m, 0), "due") }},
		{"deadline in the past", "/terms/obligations/2/due", func(m map[string]any) { placeIn(m, 2)["due"] = "2020-01-01T00:00:00Z" }},
		{"no period", "/terms/obligations/2/keep", func(m map[string]any) { delete(placeIn(m, 2), "keep") }},
		{"plain http", "/terms/obligations/0/destination", func(m map[string]any) { placeIn(m, 0)["destination"] = "http://blog.example/first" }},
		{"slot proved by a page", "/terms/obligations/0/proof", func(m map[string]any) { placeIn(m, 0)["proof"] = []any{"proof_url"} }},
		{"mention proved by a click", "/terms/obligations/2/proof", func(m map[string]any) { placeIn(m, 2)["proof"] = []any{"link", "proof_url"} }},
		{"tracked slot", "/terms/obligations/0/content/direct", func(m map[string]any) { delete(placeIn(m, 0)["content"].(map[string]any), "direct") }},
		{"no title", "/terms/obligations/1/content/copy", func(m map[string]any) { delete(placeIn(m, 1)["content"].(map[string]any), "copy") }},
		{"title too long", "/terms/obligations/1/content/copy", func(m map[string]any) {
			placeIn(m, 1)["content"].(map[string]any)["copy"] = strings.Repeat("a", 81)
		}},
		{"unknown slot", "/terms/obligations/0/space", func(m map[string]any) {
			placeIn(m, 0)["space"] = map[string]any{"id": "other", "kinds": []any{"app.slot"}}
		}},
		{"unknown blog", "/terms/obligations/2/space", func(m map[string]any) { placeIn(m, 2)["space"] = map[string]any{"id": "other"} }},
		{"one end date", "/terms/ends", func(m map[string]any) { m["ends"] = f.clock.Add(days(60)).Format(time.RFC3339) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.t = t
			terms := tradeTerms()
			tc.change(terms)
			id, hash := f.propose03(terms)
			code, body := f.send(f.publisher, "0.3", "accept", id, map[string]any{"terms_hash": hash})
			if code < 400 || docBody(t, body)["field"] != tc.field {
				t.Fatalf("accept: %d %v", code, body)
			}
			if state := dealState(t, f.db, id); state != "proposed" {
				t.Fatalf("state %s", state)
			}
			if code, body := f.send(f.publisher, "0.3", "decline", id, map[string]any{}); code != http.StatusOK {
				t.Fatalf("decline: %d %v", code, body)
			}
		})
	}
}

func TestSlotShowsOnePartnerAtATime(t *testing.T) {
	f := setupTrades(t)
	ids := make([]string, 2)
	for i := range ids {
		id, hash := f.propose03(tradeTerms())
		f.accept(id, hash)
		ids[i] = id
	}
	items := f.approvals(f.publisher)
	for _, item := range items {
		f.owner(f.publisher, http.MethodPost, "/approvals/"+item["id"].(string)+"/approve", map[string]any{"terms_hash": item["terms_hash"]})
	}
	items = f.approvals(f.payer)
	if len(items) != 2 {
		t.Fatalf("approvals: %v", items)
	}
	codes, reasons := make([]int, 2), make([]any, 2)
	var wg sync.WaitGroup
	for i, item := range items {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, body := f.owner(f.payer, http.MethodPost, "/approvals/"+item["id"].(string)+"/approve", map[string]any{"terms_hash": item["terms_hash"]})
			codes[i], reasons[i] = code, body["reason"]
		}()
	}
	wg.Wait()
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) || !slices.Contains(reasons, any("slot_taken")) {
		t.Fatalf("answers: %v %v", codes, reasons)
	}
	active := 0
	for _, id := range ids {
		if dealState(t, f.db, id) == "active" {
			active++
		}
	}
	if active != 1 {
		t.Fatalf("%d partners hold one slot", active)
	}
	id, hash := f.propose03(tradeTerms())
	if code, body := f.send(f.publisher, "0.3", "accept", id, map[string]any{"terms_hash": hash}); code != http.StatusConflict {
		t.Fatalf("accepted a trade for a taken slot: %d %v", code, body)
	}
}

func TestLatePartnerCanBePausedAndGivesTheTimeBack(t *testing.T) {
	f := setupTrades(t)
	id := f.start()
	f.see()
	ends := moment(t, placement(f.view(f.payer, id), "you", 0)["ends_at"])
	if code, _ := f.act(f.payer, id, "pause", nil); code != http.StatusConflict {
		t.Fatalf("paused a partner who still has time: %d", code)
	}

	f.later(days(7) + time.Hour)
	f.see()
	f.sweep()
	view := f.view(f.payer, id)
	if view["state"] != "missing" || view["partner"].(map[string]any)["missing"] != "late" {
		t.Fatalf("late partner: %v", view)
	}
	wantActions(t, view, "pause", "extend", "end")
	wantActions(t, f.view(f.publisher, id), "end")
	if row := obligationRow(t, f.db, id, "mention"); row["state"] != "failed" {
		t.Fatalf("a missed deadline stayed open: %v", row)
	}

	view = f.must(f.payer, id, "pause", nil)
	if view["state"] != "paused" || f.card() != nil {
		t.Fatalf("paused trade still shows a card: %v", view)
	}
	wantActions(t, view, "resume", "extend", "end")

	f.later(days(20))
	f.sweep()
	if state := placement(f.view(f.publisher, id), "partner", 0)["state"]; state != "live" {
		t.Fatalf("the clock ran while paused: %v", state)
	}
	if code, body := f.mention(id); code != http.StatusOK {
		t.Fatalf("late mention: %d %v", code, body)
	}
	view = f.view(f.payer, id)
	if view["state"] != "running" || view["you"].(map[string]any)["paused_at"] != nil || f.card() == nil {
		t.Fatalf("the pause did not lift: %v", view)
	}
	if got := moment(t, placement(view, "you", 0)["ends_at"]); !got.Equal(ends.Add(days(20))) {
		t.Fatalf("card ends %s, want %s", got, ends.Add(days(20)))
	}
}

func TestOwnerGivesALatePartnerMoreTime(t *testing.T) {
	f := setupTrades(t)
	id := f.start()
	f.see()
	f.later(days(8))
	f.see()
	f.sweep()
	for _, n := range []int{0, 31, -1} {
		if code, _ := f.act(f.payer, id, "extend", map[string]any{"days": n}); code != http.StatusBadRequest {
			t.Fatalf("%d days: %d", n, code)
		}
	}
	if code, _ := f.act(f.publisher, id, "extend", nil); code != http.StatusConflict {
		t.Fatalf("the late side gave itself time: %d", code)
	}
	view := f.must(f.payer, id, "extend", map[string]any{"days": 5})
	if view["state"] != "running" || !moment(t, placement(view, "partner", 0)["due_at"]).Equal(f.clock.AddDate(0, 0, 5)) {
		t.Fatalf("extended: %v", view)
	}
	f.later(days(5) + time.Minute)
	if view := f.view(f.payer, id); view["state"] != "missing" {
		t.Fatalf("the new deadline did not hold: %v", view)
	}
}

func TestOwnerEndsATrade(t *testing.T) {
	f := setupTrades(t)
	id := f.start()
	f.see()
	url := pathOf(f.card()["url"])
	other := joinAuto(t, f.db, f.r)
	f.cookies[other.owner], f.csrf[other.owner] = sessionForOwner(t, f.db, other.owner, f.host.Entry.BaseURL)
	for _, path := range []string{"pause", "resume", "extend", "end"} {
		if code, _ := f.act(other, id, path, nil); code != http.StatusNotFound {
			t.Fatalf("a stranger could %s: %d", path, code)
		}
	}
	if code, _ := f.owner(other, http.MethodGet, "/trades/"+id, nil); code != http.StatusNotFound {
		t.Fatalf("a stranger read the trade: %d", code)
	}
	if code, _ := f.owner(other, http.MethodPut, "/slots/"+f.slot, map[string]any{"empty": true}); code != http.StatusNotFound {
		t.Fatalf("a stranger emptied the slot: %d", code)
	}

	view := f.must(f.publisher, id, "end", nil)
	if view["state"] != "ended" || dealState(t, f.db, id) != "revoked" || f.card() != nil {
		t.Fatalf("ended: %v", view)
	}
	if code, _ := f.act(f.publisher, id, "end", nil); code != http.StatusConflict {
		t.Fatalf("ended twice: %d", code)
	}
	if rec := f.visit(http.MethodGet, url, ""); rec.Header().Get("Location") != "https://blog.example/first" {
		t.Fatalf("an old card lost its page: %s", rec.Header().Get("Location"))
	}
	id, hash := f.propose03(tradeTerms())
	f.accept(id, hash)
	if code := f.activate(f.payer, id); code != http.StatusOK {
		t.Fatalf("the slot was not freed: %d %v", code, f.approvals(f.payer))
	}
}

func TestEmptiedSlotCountsAsMissingAndThenAsRemoved(t *testing.T) {
	f := setupTrades(t)
	id := f.start()
	f.see()
	f.mention(id)
	empty := func(on bool) {
		if code, body := f.owner(f.payer, http.MethodPut, "/slots/"+f.slot, map[string]any{"empty": on}); code != http.StatusOK {
			t.Fatalf("empty %v: %d %v", on, code, body)
		}
	}
	empty(true)
	if f.card() != nil {
		t.Fatal("an emptied slot shows a card")
	}
	view := f.view(f.publisher, id)
	if view["partner"].(map[string]any)["missing"] != "emptied" {
		t.Fatalf("emptied: %v", view)
	}
	wantActions(t, view, "pause", "end")
	empty(false)
	f.sweep()
	if dealState(t, f.db, id) != "active" || f.card() == nil {
		t.Fatal("a short break ended the trade")
	}
	empty(true)
	f.later(25 * time.Hour)
	f.sweep()
	if state := dealState(t, f.db, id); state != "disputed" {
		t.Fatalf("state %s", state)
	}
	view = f.view(f.publisher, id)
	if view["partner"].(map[string]any)["missing"] != "removed" {
		t.Fatalf("removed: %v", view)
	}
	wantActions(t, view, "pause", "extend", "end")
	empty(false)
	view = f.must(f.publisher, id, "extend", nil)
	if dealState(t, f.db, id) != "active" || view["state"] != "running" || f.card() == nil {
		t.Fatalf("extend did not reopen: %v", view)
	}
}

func TestRemovedMentionIsNoticedAfterTwoMisses(t *testing.T) {
	f := setupTrades(t)
	id := f.start()
	f.see()
	f.mention(id)
	f.status = http.StatusNotFound
	f.later(25 * time.Hour)
	f.sweep()
	if dealState(t, f.db, id) != "active" {
		t.Fatal("one miss counted as removed")
	}
	f.later(25 * time.Hour)
	f.sweep()
	view := f.view(f.payer, id)
	if dealState(t, f.db, id) != "disputed" || view["partner"].(map[string]any)["missing"] != "removed" {
		t.Fatalf("removed: %v", view)
	}
	wantActions(t, view, "pause", "extend", "end")
	f.must(f.payer, id, "end", nil)
	if state := dealState(t, f.db, id); state != "revoked" {
		t.Fatalf("state %s", state)
	}
}

func TestSlotIgnoresOtherSitesAndCountsPeople(t *testing.T) {
	f := setupTrades(t)
	id := f.start()
	card := f.card()
	f.visit(http.MethodPost, pathOf(card["seen_url"]), "https://elsewhere.example")
	f.visit(http.MethodPost, "/slots/"+f.slot+"/seen/c_other", "https://app.example")
	if row := obligationRow(t, f.db, id, "first"); row["state"] == "verified" {
		t.Fatal("another site proved the card")
	}
	open := pathOf(card["url"])
	rec := f.visit(http.MethodGet, open, "")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://blog.example/first" {
		t.Fatalf("open: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	bot := httptest.NewRequest(http.MethodGet, open, nil)
	bot.Header.Set("User-Agent", "Googlebot/2.1")
	f.r.ServeHTTP(httptest.NewRecorder(), bot)
	if opens := placement(f.view(f.payer, id), "you", 0)["opens"]; opens != float64(1) {
		t.Fatalf("opens %v", opens)
	}
	f.host.SlotLimiter = NewIPRateLimiter(1, time.Minute)
	for range 3 {
		if rec := f.visit(http.MethodGet, open, ""); rec.Header().Get("Location") != "https://blog.example/first" {
			t.Fatalf("a limited visitor lost the page: %d", rec.Code)
		}
	}
	if opens := placement(f.view(f.payer, id), "you", 0)["opens"]; opens != float64(2) {
		t.Fatalf("opens over the limit: %v", opens)
	}
	if rec := f.visit(http.MethodGet, "/slots/"+f.slot, ""); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("over the limit: %d", rec.Code)
	}
	f.host.SlotLimiter = nil
	if rec := f.visit(http.MethodGet, "/slots/"+f.slot, "https://app.example"); rec.Header().Get("Access-Control-Allow-Origin") == "" || rec.Header().Get("Access-Control-Allow-Credentials") == "true" {
		t.Fatalf("CORS: %v", rec.Header())
	}
	if rec := f.visit(http.MethodGet, "/slots/sl_none", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown slot: %d", rec.Code)
	}
	if rec := f.visit(http.MethodGet, "/slot.js", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "allagio-slot") {
		t.Fatalf("script: %d", rec.Code)
	}
}

func TestAnUnseenSlotIsMissing(t *testing.T) {
	f := setupTrades(t)
	id := f.start()
	f.see()
	f.mention(id)
	f.later(days(7) + time.Hour)
	if view := f.view(f.publisher, id); view["partner"].(map[string]any)["missing"] != "not_seen" {
		t.Fatalf("unseen: %v", view)
	}
	f.must(f.publisher, id, "pause", nil)
	f.see()
	f.sweep()
	if view := f.view(f.publisher, id); view["state"] != "running" {
		t.Fatalf("seen again: %v", view)
	}
}

func TestMentionProofHasToComeFromTheAgreedSite(t *testing.T) {
	f := setupTrades(t)
	id := f.start()
	f.putPlace(f.publisher, "blog", "blog.article", "https://elsewhere.example/")
	for _, tc := range []struct {
		by              party04
		obligation, url string
	}{{f.publisher, "mention", "https://elsewhere.example/post"}, {f.payer, "first", "https://app.example/"}} {
		code, body := f.send(tc.by, "0.3", "execute", id, map[string]any{"obligation": tc.obligation, "proof_url": tc.url})
		if code < 400 {
			t.Fatalf("%s: %d %v", tc.obligation, code, body)
		}
	}
}

func TestTradeValueStaysWithItsOwner(t *testing.T) {
	f := setupTrades(t)
	id := f.start()
	for _, bad := range []map[string]any{{"amount_minor": -1, "currency": "EUR"}, {"amount_minor": 5, "currency": "euro"}, {"currency": "EUR"}} {
		if code, _ := f.owner(f.payer, http.MethodPut, "/trades/"+id+"/value", bad); code != http.StatusBadRequest {
			t.Fatalf("%v: %d", bad, code)
		}
	}
	if code, body := f.owner(f.payer, http.MethodPut, "/trades/"+id+"/value", map[string]any{"amount_minor": 12000, "currency": "EUR"}); code != http.StatusOK || body["you"].(map[string]any)["value"].(map[string]any)["amount_minor"] != float64(12000) {
		t.Fatalf("value: %d %v", code, body)
	}
	if partner := f.view(f.publisher, id)["partner"].(map[string]any); partner["value"] != nil {
		t.Fatalf("the partner sees the value: %v", partner)
	}
}

func TestAgentReadsTheSnippetOnce(t *testing.T) {
	f := setupTrades(t)
	rec, body := postJSON(t, f.r, http.MethodGet, "/orp/slots", nil, bearerHeader(f.payer.token))
	items, _ := body["slots"].([]any)
	if rec.Code != http.StatusOK || len(items) != 1 || !strings.Contains(str(items[0].(map[string]any)["snippet"]), `slot-id="`+f.slot+`"`) {
		t.Fatalf("slots: %d %v", rec.Code, body)
	}
	if rec, _ := postJSON(t, f.r, http.MethodGet, "/orp/slots", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anyone lists slots: %d", rec.Code)
	}
	if rec, body := postJSON(t, f.r, http.MethodGet, "/orp/slots", nil, bearerHeader(f.publisher.token)); rec.Code != http.StatusOK || len(body["slots"].([]any)) != 0 {
		t.Fatalf("the blog has a slot: %v", body)
	}
}
