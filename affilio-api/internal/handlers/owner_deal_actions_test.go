package handlers

import (
	"context"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"
)

func (f *permissionFixture) do(p party04, method, path string, payload any, want int) map[string]any {
	f.t.Helper()
	code, body := f.owner(p, method, path, payload)
	if code != want {
		f.t.Fatalf("%s %s: got %d, want %d: %v", method, path, code, want, body)
	}
	return body
}

func (f *permissionFixture) deal(p party04, id string) map[string]any {
	f.t.Helper()
	return f.do(p, http.MethodGet, "/deals/"+id, nil, http.StatusOK)["deal"].(map[string]any)
}

func (f *permissionFixture) byHand() {
	f.t.Helper()
	claimOwner(f.t, f.db, f.publisher.owner)
	for _, p := range []party04{f.payer, f.publisher} {
		f.permit(p, map[string]any{"steps": map[string]any{"accept": "ask", "propose": "off"}})
	}
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"publish": "off"}})
	f.hosted.Deals.FetchPage = func(context.Context, string) (string, bool) { return "", false }
}

func handAnswer(f *permissionFixture, changes map[string]any) map[string]any {
	answer := map[string]any{
		"place":      map[string]any{"kind": "web.article", "title": "Working for yourself", "url": "https://working.example"},
		"price":      map[string]any{"amount_minor": 18000, "currency": "EUR"},
		"publish_on": f.stamp().AddDate(0, 0, 20).Format(time.DateOnly), "keep": "P3M", "message": "My readers ask me which app to use.",
	}
	maps.Copy(answer, changes)
	maps.DeleteFunc(answer, func(_ string, value any) bool { return value == nil })
	return answer
}

func TestTwoOwnersFinishADealByHand(t *testing.T) {
	f := setupPermissions(t)
	request := f.listed(f.payer, "Blog mention for a recipe app")
	f.byHand()
	path := "/marketplace/requests/" + request + "/answers"
	id := f.do(f.publisher, http.MethodPost, path, handAnswer(f, nil), http.StatusCreated)["deal"].(map[string]any)["id"].(string)
	if again := f.do(f.publisher, http.MethodPost, path, handAnswer(f, nil), http.StatusConflict); !strings.Contains(again["error"].(string), "open answer") {
		t.Fatalf("second answer %v", again)
	}

	mine, theirs := f.deal(f.publisher, id), f.deal(f.payer, id)
	if mine["request"] != request || mine["your_turn"] != false || mine["answer_by"] == nil || theirs["your_turn"] != true {
		t.Fatalf("publisher %v\nsponsor %v", mine, theirs)
	}
	place := theirs["places"].([]any)[0].(map[string]any)
	if place["title"] != "Working for yourself" || place["url"] != nil {
		t.Fatalf("the address is out before the deal: %v", place)
	}
	if !strings.Contains(f.inboxText(f.payer), "My readers ask me") || strings.Contains(f.inboxText(f.payer), "working.example") {
		t.Fatal("the sponsor reads the message and not the address")
	}
	if status := f.do(f.publisher, http.MethodGet, "/spaces", nil, http.StatusOK)["spaces"].([]any)[0].(map[string]any)["status"]; status != "withdrawn" {
		t.Fatalf("an answer listed the blog: %v", status)
	}

	yes := map[string]any{"terms_hash": theirs["terms_hash"]}
	f.do(f.publisher, http.MethodPost, "/deals/"+id+"/accept", yes, http.StatusConflict)
	f.do(f.payer, http.MethodPost, "/deals/"+id+"/accept", map[string]any{"terms_hash": "sha256:old"}, http.StatusConflict)
	started := f.do(f.payer, http.MethodPost, "/deals/"+id+"/accept", yes, http.StatusOK)["deal"].(map[string]any)
	if started["state"] != "active" || started["your_turn"] != false || started["places"].([]any)[0].(map[string]any)["url"] != "https://working.example" {
		t.Fatalf("started %v", started)
	}
	f.do(f.payer, http.MethodPost, "/deals/"+id+"/accept", yes, http.StatusConflict)
	f.do(f.payer, http.MethodPost, "/deals/"+id+"/decline", nil, http.StatusConflict)

	done := map[string]any{"obligation": "placement", "url": "https://working.example/post"}
	f.do(f.payer, http.MethodPost, "/deals/"+id+"/done", done, http.StatusForbidden)
	f.do(f.publisher, http.MethodPost, "/deals/"+id+"/done", done, http.StatusOK)
	if confirm := f.deal(f.payer, id)["confirm"].([]any)[0].(map[string]any); confirm["yours"] != true || confirm["obligation"] != "placement" {
		t.Fatalf("the sponsor is not asked: %v", confirm)
	}
}

func TestOwnerTakesAnAnswerBack(t *testing.T) {
	f := setupPermissions(t)
	request := f.listed(f.payer, "Blog mention for a recipe app")
	f.byHand()
	path := "/marketplace/requests/" + request + "/answers"
	id := f.do(f.publisher, http.MethodPost, path, handAnswer(f, map[string]any{"list": true}), http.StatusCreated)["deal"].(map[string]any)["id"].(string)
	space := f.do(f.publisher, http.MethodGet, "/spaces", nil, http.StatusOK)["spaces"].([]any)[0].(map[string]any)
	if space["status"] != "listed" {
		t.Fatalf("the owner asked to list it: %v", space)
	}
	back := f.do(f.publisher, http.MethodPost, "/deals/"+id+"/decline", nil, http.StatusOK)["deal"].(map[string]any)
	if back["state"] != "declined" || back["answer_by"] != nil {
		t.Fatalf("taken back %v", back)
	}
	swap := handAnswer(f, map[string]any{"place": nil, "price": nil, "space": space["id"], "return": "A line about my blog in your newsletter"})
	id = f.do(f.publisher, http.MethodPost, path, swap, http.StatusCreated)["deal"].(map[string]any)["id"].(string)
	if deal := f.deal(f.payer, id); deal["kind"] != "swap" || deal["your_turn"] != true {
		t.Fatalf("swap %v", deal)
	}
}

func TestAnAgentsProposalWaitsForTheOtherOwner(t *testing.T) {
	f := setupPermissions(t)
	claimOwner(t, f.db, f.publisher.owner)
	code, body := f.propose(paidMention(1500))
	if code != http.StatusOK {
		t.Fatalf("propose %d %v", code, body)
	}
	id := body["deal"].(string)
	hash := map[string]any{"terms_hash": f.deal(f.publisher, id)["terms_hash"]}
	agreed := f.do(f.publisher, http.MethodPost, "/deals/"+id+"/accept", hash, http.StatusOK)["deal"].(map[string]any)
	if agreed["state"] != "awaiting" || agreed["your_turn"] != false {
		t.Fatalf("the payer's owner still has to answer: %v", agreed)
	}
	if started := f.do(f.payer, http.MethodPost, "/deals/"+id+"/accept", hash, http.StatusOK)["deal"].(map[string]any); started["state"] != "active" {
		t.Fatalf("both owners said yes: %v", started)
	}
}

func TestOwnerAnswerNamesTheWrongField(t *testing.T) {
	f := setupPermissions(t)
	request := f.listed(f.payer, "Blog mention for a recipe app")
	path := "/marketplace/requests/" + request + "/answers"
	for field, changes := range map[string]map[string]any{
		"space":      {"place": nil},
		"place/url":  {"place": map[string]any{"kind": "web.article", "title": "Working for yourself"}},
		"price":      {"price": nil},
		"publish_on": {"publish_on": "2020-01-01"},
		"keep":       {"keep": "3 months"},
		"label":      {"label": "x"},
		"message":    {"message": "Write to me@example.com"},
	} {
		if refused := f.do(f.publisher, http.MethodPost, path, handAnswer(f, changes), http.StatusBadRequest); refused["field"] != field {
			t.Errorf("%s: %v", field, refused)
		}
	}
	f.do(f.payer, http.MethodPost, path, handAnswer(f, nil), http.StatusForbidden)
	f.do(f.publisher, http.MethodPost, "/marketplace/requests/req_gone/answers", handAnswer(f, nil), http.StatusNotFound)
}
