package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type dealPageFixture struct {
	*disputeFixture
	admin, public *gin.Engine
}

// finishedMention is a deal whose mention was found and whose money arrived.
func finishedMention(t *testing.T) *dealPageFixture {
	t.Helper()
	f := &dealPageFixture{disputeFixture: verifiedMention(t), admin: gin.New(), public: gin.New()}
	claimOwner(t, f.db, f.publisher.owner)
	f.exec(`UPDATE orp_payouts SET state='paid', answer='confirm', answered_at=NOW() WHERE deal_id=$1`, f.id)
	f.admin.GET("/queue", f.hosted.DealPagesToConfirm)
	f.admin.POST("/:id/answer", f.hosted.AnswerDealPage)
	site := &HostedHandler{DB: f.db, BaseURL: f.hosted.BaseURL, AssetsPath: "../../../affilio-wp/admin/build", DownloadsPath: t.TempDir()}
	site.Mount(f.public)
	return f
}

func (f *dealPageFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Pool.Exec(context.Background(), query, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *dealPageFixture) read(p party04) map[string]any {
	f.t.Helper()
	code, page := f.owner(p, http.MethodGet, "/deals/"+f.id+"/page", nil)
	if code != http.StatusOK {
		f.t.Fatalf("page: %d %v", code, page)
	}
	return page
}

func (f *dealPageFixture) wantsState(p party04, state string) map[string]any {
	f.t.Helper()
	page := f.read(p)
	if page["state"] != state {
		f.t.Fatalf("state %v, want %s: %v", page["state"], state, page)
	}
	return page
}

func ownPart(name string) map[string]any {
	return map[string]any{"name": name, "website": "https://" + strings.ToLower(name) + ".example", "comment": "It went well for " + name + "."}
}

func (f *dealPageFixture) sayYes(p party04, part map[string]any) {
	f.t.Helper()
	part["page_hash"] = f.read(p)["page_hash"]
	if code, body := f.owner(p, http.MethodPut, "/deals/"+f.id+"/page", part); code != http.StatusOK {
		f.t.Fatalf("yes: %d %v", code, body)
	}
}

// bothSayYes ends with both owners on the same page.
func (f *dealPageFixture) bothSayYes() {
	f.t.Helper()
	f.sayYes(f.payer, ownPart("Ledger"))
	f.sayYes(f.publisher, ownPart("Letter"))
	f.wantsState(f.payer, "changed")
	f.sayYes(f.payer, ownPart("Ledger"))
	f.wantsState(f.payer, "waiting")
	f.wantsState(f.publisher, "waiting")
}

func (f *dealPageFixture) confirm(answer map[string]any) (int, map[string]any) {
	f.t.Helper()
	rec, body := postJSON(f.t, f.admin, http.MethodPost, "/"+f.id+"/answer", answer, nil)
	return rec.Code, body
}

func (f *dealPageFixture) queue() []any {
	f.t.Helper()
	rec, body := postJSON(f.t, f.admin, http.MethodGet, "/queue", nil, nil)
	if rec.Code != http.StatusOK {
		f.t.Fatalf("queue: %d %v", rec.Code, body)
	}
	return body["pages"].([]any)
}

func (f *dealPageFixture) publish() string {
	f.t.Helper()
	f.bothSayYes()
	waiting := f.queue()
	if len(waiting) != 1 {
		f.t.Fatalf("queue %v", waiting)
	}
	if code, body := f.confirm(map[string]any{"page_hash": waiting[0].(map[string]any)["page_hash"], "real": true}); code != http.StatusOK || body["published"] != true {
		f.t.Fatalf("confirm: %d %v", code, body)
	}
	address := str(f.wantsState(f.publisher, "live")["url"])
	return address[strings.LastIndex(address, "/")+1:]
}

func (f *dealPageFixture) get(path string) (int, string) {
	f.t.Helper()
	rec := httptest.NewRecorder()
	f.public.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code, rec.Body.String()
}

func (f *dealPageFixture) wantsPrivate(slug string) {
	f.t.Helper()
	code, page := f.get("/deals/" + slug)
	if code != http.StatusNotFound || !strings.Contains(page, "No deal to see here.") || strings.Contains(page, "Ledger") {
		f.t.Fatalf("/deals/%s: %d %s", slug, code, page)
	}
	if code, list := f.get("/deals/"); code != http.StatusOK || !strings.Contains(list, noPublishedDeals) || strings.Contains(list, "Ledger") {
		f.t.Fatalf("/deals/: %d %s", code, list)
	}
	for _, path := range []string{"/v1/deals/finished/", "/deals/"} {
		for _, end := range []string{"", ".md"} {
			code, body := f.get(path + slug + end)
			neverCode, never := f.get(path + "never-there" + end)
			if code != http.StatusNotFound || code != neverCode || body != never {
				f.t.Fatalf("%s%s%s: %d %s", path, slug, end, code, body)
			}
		}
	}
	for _, path := range []string{"/v1/deals/finished", "/deals.md"} {
		if code, body := f.get(path); code != http.StatusOK || !strings.Contains(body, noPublishedDeals) || strings.Contains(body, "Ledger") {
			f.t.Fatalf("%s: %d %s", path, code, body)
		}
	}
}

func TestAFinishedDealIsPublicOnlyAfterThreeYeses(t *testing.T) {
	f := finishedMention(t)
	f.wantsPrivate("ledger-and-letter")
	slug := f.publish()
	if slug != "ledger-and-letter" {
		t.Fatalf("address %q", slug)
	}
	if left := f.queue(); len(left) != 0 {
		t.Fatalf("queue %v", left)
	}
	for _, path := range []string{"/v1/deals/finished", "/v1/deals/finished/" + slug, "/deals/" + slug + ".md"} {
		code, body := f.get(path)
		if code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, code, body)
		}
		for _, shown := range []string{"Ledger", "https://letter.example", "$15", "Affiliate link", "It went well for Letter.", "Allagio opened the page and found the mention.", "Letter confirmed that the money arrived.", "A person at Allagio confirmed", "the mention is still there. It stays up until at least"} {
			if !strings.Contains(body, shown) {
				t.Fatalf("%s doesn't show %q: %s", path, shown, body)
			}
		}
		for _, private := range []string{f.id, f.payer.owner, f.publisher.owner, f.payer.party, noPublishedDeals} {
			if strings.Contains(body, private) {
				t.Fatalf("%s shows %q: %s", path, private, body)
			}
		}
	}
}

func TestAFinishedDealReadsWithoutJavaScript(t *testing.T) {
	f := finishedMention(t)
	slug := f.publish()
	code, page := f.get("/deals/" + slug)
	if code != http.StatusOK || strings.Contains(page, "{{") || strings.Contains(page, "No deal to see here.") {
		t.Fatalf("page: %d %s", code, page)
	}
	for _, shown := range []string{"<title>Ledger and Letter: a finished deal on Allagio</title>", "<h1>Ledger and Letter</h1>", "It went well for Ledger.", "Allagio opened the page and found the mention."} {
		if !strings.Contains(page, shown) {
			t.Errorf("page doesn't show %q", shown)
		}
	}
	code, list := f.get("/deals/")
	if code != http.StatusOK || !strings.Contains(list, "/deals/"+slug+`">Ledger and Letter</a>`) || strings.Contains(list, noPublishedDeals) {
		t.Fatalf("list: %d %s", code, list)
	}
	code, news := f.owner(f.payer, http.MethodGet, "/deals/"+f.id, nil)
	ownPage, _ := news["deal"].(map[string]any)["public_page"].(map[string]any)
	if code != http.StatusOK || ownPage["state"] != "live" {
		t.Fatalf("deal: %d %v", code, news)
	}
}

func TestAChangeClearsEveryYes(t *testing.T) {
	f := finishedMention(t)
	slug := f.publish()
	part := ownPart("Letter")
	part["hide_price"] = true
	f.sayYes(f.publisher, part)
	f.wantsPrivate(slug)
	f.wantsState(f.payer, "changed")
	f.sayYes(f.payer, ownPart("Ledger"))
	f.wantsState(f.payer, "waiting")
	f.wantsPrivate(slug)
	hash := f.queue()[0].(map[string]any)["page_hash"]
	if code, _ := f.confirm(map[string]any{"page_hash": hash, "real": true}); code != http.StatusOK {
		t.Fatalf("confirm: %d", code)
	}
	for _, path := range []string{"/v1/deals/finished/" + slug, "/deals/" + slug + ".md"} {
		if _, body := f.get(path); !strings.Contains(body, hiddenPrice) || strings.Contains(body, "$15") {
			t.Fatalf("%s: the price isn't hidden: %s", path, body)
		}
	}
}

func TestAYesIsForThePageThatWasRead(t *testing.T) {
	f := finishedMention(t)
	old := f.read(f.payer)["page_hash"]
	f.sayYes(f.publisher, ownPart("Letter"))
	part := ownPart("Ledger")
	part["page_hash"] = old
	if code, body := f.owner(f.payer, http.MethodPut, "/deals/"+f.id+"/page", part); code != http.StatusConflict {
		t.Fatalf("a yes to an old page: %d %v", code, body)
	}
	part["page_hash"] = f.read(f.payer)["page_hash"]
	for field, value := range map[string]string{"name": "", "website": "http://ledger.example", "comment": "Write to me@ledger.example"} {
		kept := part[field]
		part[field] = value
		if code, body := f.owner(f.payer, http.MethodPut, "/deals/"+f.id+"/page", part); code != http.StatusBadRequest || body["field"] != field {
			t.Fatalf("%s %q: %d %v", field, value, code, body)
		}
		part[field] = kept
	}
	f.sayYes(f.payer, ownPart("Ledger"))
	f.sayYes(f.publisher, ownPart("Letter"))
	hash := f.queue()[0].(map[string]any)["page_hash"]
	if code, _ := f.owner(f.payer, http.MethodPost, "/deals/"+f.id+"/page/withdraw", nil); code != http.StatusOK {
		t.Fatalf("take back: %d", code)
	}
	if code, body := f.confirm(map[string]any{"page_hash": hash, "real": true}); code != http.StatusConflict {
		t.Fatalf("confirmed without both yeses: %d %v", code, body)
	}
	f.wantsState(f.payer, "form")
	f.wantsState(f.publisher, "waiting")
}

func TestEitherOwnerTakesThePageDown(t *testing.T) {
	f := finishedMention(t)
	slug := f.publish()
	f.exec(`UPDATE orp_deals SET state='disputed' WHERE id=$1`, f.id)
	f.wantsState(f.payer, "live")
	if code, _ := f.owner(f.payer, http.MethodPost, "/deals/"+f.id+"/page/withdraw", nil); code != http.StatusOK {
		t.Fatalf("take down: %d", code)
	}
	f.wantsPrivate(slug)
	f.exec(`UPDATE orp_deals SET state='active' WHERE id=$1`, f.id)
	mine, theirs := f.wantsState(f.payer, "down"), f.wantsState(f.publisher, "down")
	if mine["taken_down"].(map[string]any)["by_you"] != true || theirs["taken_down"].(map[string]any)["by_you"] != false {
		t.Fatalf("who took it down: %v %v", mine, theirs)
	}
	f.sayYes(f.payer, ownPart("Ledger"))
	f.wantsPrivate(slug)
	f.sayYes(f.publisher, ownPart("Letter"))
	f.wantsState(f.payer, "live")
	if code, _ := f.get("/deals/" + slug + ".md"); code != http.StatusOK {
		t.Fatalf("the page didn't return: %d", code)
	}
}

func TestAllagioRefusesAPage(t *testing.T) {
	f := finishedMention(t)
	f.bothSayYes()
	hash := f.queue()[0].(map[string]any)["page_hash"]
	if code, _ := f.confirm(map[string]any{"page_hash": hash, "real": false}); code != http.StatusBadRequest {
		t.Fatalf("a no without a reason: %d", code)
	}
	if code, body := f.confirm(map[string]any{"page_hash": hash, "real": false, "reason": "Both sides are the same person."}); code != http.StatusOK || body["published"] != false {
		t.Fatalf("refuse: %d %v", code, body)
	}
	if page := f.wantsState(f.payer, "form"); page["refusal"] != "Both sides are the same person." {
		t.Fatalf("no reason: %v", page)
	}
	f.wantsPrivate("ledger-and-letter")
}

func TestThePageSaysWhenTheMentionIsGone(t *testing.T) {
	f := finishedMention(t)
	slug := f.publish()
	f.page = "<p>nothing here</p>"
	f.nextDay()
	for _, end := range []string{"", ".md"} {
		if _, body := f.get("/deals/" + slug + end); !strings.Contains(body, "the mention is no longer there") {
			t.Fatalf("the page still shows the mention: %s", body)
		}
	}
}

func (f *dealPageFixture) content() string {
	f.t.Helper()
	text, err := json.Marshal(f.read(f.payer)["page"])
	if err != nil {
		f.t.Fatal(err)
	}
	return string(text)
}

func TestThePageSaysOnlyWhatAllagioSaw(t *testing.T) {
	f := finishedMention(t)
	f.exec(`UPDATE orp_deals SET obligations=obligations #- '{0,method}' WHERE id=$1`, f.id)
	if page := f.content(); strings.Contains(page, "Allagio opened") || strings.Contains(page, `"mentions"`) || !strings.Contains(page, "People reached the page through the tracked link.") {
		t.Fatalf("clicks read as a look: %s", page)
	}
}

func TestThePageNeverShowsTheAgentsTitle(t *testing.T) {
	f := finishedMention(t)
	f.exec(`UPDATE orp_deals SET terms=jsonb_set(terms,'{title}','"€15 mention, ask jo@brand.example"') WHERE id=$1`, f.id)
	if page := f.content(); strings.Contains(page, "€15") || strings.Contains(page, "jo@") || !strings.Contains(page, `"title":"A mention`) {
		t.Fatalf("title: %s", page)
	}
}

func TestWorkDoneAgainHasItsOwnDate(t *testing.T) {
	f := finishedMention(t)
	f.exec(`UPDATE orp_inbox SET message=jsonb_set(message,'{body,at}','"2026-01-05T08:00:00Z"') WHERE message->>'deal'=$1 AND message->>'type'='receipt'`, f.id)
	if page := f.content(); !strings.Contains(page, "2026-01-05") {
		t.Fatalf("first proof: %s", page)
	}
	f.exec(`UPDATE orp_deals SET obligations=jsonb_set(obligations,'{0,again_at}','"2026-01-08T08:00:00Z"') WHERE id=$1`, f.id)
	if page := f.content(); strings.Contains(page, "2026-01-05") {
		t.Fatalf("the old proof counts: %s", page)
	}
}

func TestALongerStayKeepsTheYeses(t *testing.T) {
	f := finishedMention(t)
	f.bothSayYes()
	f.exec(`UPDATE orp_deals SET obligations=jsonb_set(obligations,'{0,keep_until}','"2030-01-08T08:00:00Z"') WHERE id=$1`, f.id)
	f.wantsState(f.payer, "waiting")
	if len(f.queue()) != 1 {
		t.Fatal("the page left the queue")
	}
}

func TestAPageCanGoDownDuringADispute(t *testing.T) {
	f := finishedMention(t)
	slug := f.publish()
	f.exec(`UPDATE orp_payouts SET state='sent', answered_at=NULL WHERE deal_id=$1`, f.id)
	if code, body := f.owner(f.payer, http.MethodPost, "/deals/"+f.id+"/page/withdraw", nil); code != http.StatusOK {
		t.Fatalf("withdraw: %d %v", code, body)
	}
	if page := f.wantsState(f.payer, "down"); page["finished"] != false {
		t.Fatalf("the deal still counts as finished: %v", page)
	}
	f.wantsPrivate(slug)
}

func TestClosingAnAccountTakesThePageDown(t *testing.T) {
	f := finishedMention(t)
	slug := f.publish()
	f.exec(`DELETE FROM deal_page_sides WHERE owner_id=$1::uuid`, f.payer.owner)
	f.wantsPrivate(slug)
}

func TestOnlyAFinishedDealCanHaveAPage(t *testing.T) {
	for name, change := range map[string]string{
		"money that hasn't arrived": `UPDATE orp_payouts SET state='sent', answered_at=NULL WHERE deal_id=$1`,
		"no payment yet":            `DELETE FROM orp_payouts WHERE deal_id=$1`,
		"money for other work":      `UPDATE orp_payouts SET basis_obligation='elsewhere' WHERE deal_id=$1`,
		"a test payment":            `UPDATE orp_payouts SET rail='test' WHERE deal_id=$1`,
		"work that isn't proved":    `UPDATE orp_deals SET obligations=jsonb_set(obligations,'{0,state}','"claimed"') WHERE id=$1`,
		"Allagio's own test page":   `UPDATE orp_deals SET obligations=jsonb_set(obligations,'{0,test_fixture}','true') WHERE id=$1`,
		"an open dispute": `INSERT INTO orp_disputes(id, deal_id, obligation, opener, claim, state_before, notes, opened_at, ends_at)
SELECT 'dsp_page', id, 'placement', offerer_party, 'not_done', 'verified', '[]', NOW(), NOW()+INTERVAL '1 day' FROM orp_deals WHERE id=$1`,
		"a test deal":          `UPDATE orp_deals SET terms=jsonb_set(terms,'{title}','"TEST mention"') WHERE id=$1`,
		"a deal called off":    `UPDATE orp_deals SET state='revoked' WHERE id=$1`,
		"an account of agents": `UPDATE owners SET human_login=false, agent_only=true WHERE id=(SELECT acceptor_owner FROM orp_deals WHERE id=$1)`,
		"one account on both sides": `UPDATE owners SET account_id=(SELECT offerer_owner FROM orp_deals WHERE id=$1)
WHERE id=(SELECT acceptor_owner FROM orp_deals WHERE id=$1)`,
	} {
		t.Run(name, func(t *testing.T) {
			f := finishedMention(t)
			hash := f.read(f.payer)["page_hash"]
			f.exec(change, f.id)
			part := ownPart("Ledger")
			part["page_hash"] = hash
			for method, payload := range map[string]any{http.MethodGet: nil, http.MethodPut: part} {
				if code, body := f.owner(f.payer, method, "/deals/"+f.id+"/page", payload); code != http.StatusConflict {
					t.Fatalf("%s: %d %v", method, code, body)
				}
			}
		})
	}
}

func TestAFinishedDealInANewsletterHasNoLook(t *testing.T) {
	f := setupPermissions(t)
	claimOwner(t, f.db, f.publisher.owner)
	id := f.runningDeal(newsletterTerms(t))
	f.report(id, map[string]any{})
	if code, body := f.owner(f.payer, http.MethodPost, "/deals/"+id+"/confirm", map[string]any{"obligation": "placement", "ran": true}); code != http.StatusOK {
		t.Fatalf("confirm: %d %v", code, body)
	}
	path := "/deals/" + id + "/payouts/" + str(f.payment(f.payer, id)["id"])
	f.owner(f.payer, http.MethodPost, path, map[string]any{"answer": "sent"})
	if code, body := f.owner(f.publisher, http.MethodPost, path, map[string]any{"answer": "confirm"}); code != http.StatusOK {
		t.Fatalf("arrived: %d %v", code, body)
	}
	code, body := f.owner(f.publisher, http.MethodGet, "/deals/"+id+"/page", nil)
	if code != http.StatusOK {
		t.Fatalf("page: %d %v", code, body)
	}
	page := body["page"].(map[string]any)
	proof := page["proof"].([]any)
	if page["mentions"] != nil || page["kind"] != "Paid mention" || !slices.ContainsFunc(proof, func(line any) bool {
		return line.(map[string]any)["text"] == "The other side confirmed the mention in a newsletter issue. Allagio could not open it."
	}) {
		t.Fatalf("page %v", page)
	}
	for _, line := range proof {
		if line.(map[string]any)["at"] == nil {
			t.Fatalf("no date: %v", line)
		}
	}
}

func TestPriceText(t *testing.T) {
	for _, test := range []struct {
		minor int64
		code  string
		want  string
	}{{26000, "EUR", "€260"}, {1550, "USD", "$15.50"}, {500, "JPY", "500 JPY"}, {1000, "CHF", "10 CHF"}} {
		if got := priceText(test.minor, test.code); got != test.want {
			t.Errorf("%d %s: %q, want %q", test.minor, test.code, got, test.want)
		}
	}
}
