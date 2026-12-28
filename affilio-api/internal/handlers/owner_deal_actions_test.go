package handlers

import (
	"context"
	"maps"
	"net/http"
	"slices"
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

func (f *permissionFixture) lastEvent(p party04, id string) map[string]any {
	f.t.Helper()
	events := f.do(p, http.MethodGet, "/deals/"+id, nil, http.StatusOK)["events"].([]any)
	for _, event := range slices.Backward(events) {
		if event := event.(map[string]any); event["type"] == "deal" {
			return event
		}
	}
	f.t.Fatalf("no deal event: %v", events)
	return nil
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
	if sent := f.lastEvent(f.payer, id); sent["by"] != f.publisher.party || sent["note"] != "My readers ask me which app to use." {
		t.Fatalf("who sent it: %v", sent)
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
	if agreed := f.lastEvent(f.publisher, id); agreed["by"] != f.payer.party || agreed["state"] != "active" {
		t.Fatalf("who said yes: %v", agreed)
	}
	f.do(f.payer, http.MethodPost, "/deals/"+id+"/accept", yes, http.StatusConflict)
	f.do(f.payer, http.MethodPost, "/deals/"+id+"/decline", nil, http.StatusConflict)
	f.do(f.payer, http.MethodPost, "/deals/"+id+"/decline?owner="+f.publisher.owner, nil, http.StatusNotFound)

	done := map[string]any{"obligation": "placement", "url": "https://working.example/post"}
	f.do(f.payer, http.MethodPost, "/deals/"+id+"/done", done, http.StatusForbidden)
	f.do(f.publisher, http.MethodPost, "/deals/"+id+"/done", done, http.StatusOK)
	seen := f.deal(f.payer, id)
	if confirm := seen["confirm"].([]any)[0].(map[string]any); confirm["yours"] != true || confirm["obligation"] != "placement" {
		t.Fatalf("the sponsor is not asked: %v", confirm)
	}
	if reported := seen["obligations"].([]any)[0].(map[string]any); reported["url"] != done["url"] {
		t.Fatalf("the sponsor can't open the post: %v", reported)
	}
	if reported := f.lastEvent(f.payer, id); reported["by"] != f.publisher.party {
		t.Fatalf("who reported it: %v", reported)
	}
	f.do(f.payer, http.MethodPost, "/deals/"+id+"/confirm", map[string]any{"obligation": "placement", "ran": true}, http.StatusOK)
	if confirmed := f.lastEvent(f.publisher, id); confirmed["by"] != f.payer.party {
		t.Fatalf("who confirmed it: %v", confirmed)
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
	if back["state"] != "declined" || back["request"] != request || back["answer_by"] != nil {
		t.Fatalf("taken back %v", back)
	}
	if ended := f.lastEvent(f.payer, id); ended["by"] != f.publisher.party || ended["state"] != "declined" {
		t.Fatalf("who took it back: %v", ended)
	}
	swap := handAnswer(f, map[string]any{"place": nil, "price": nil, "space": space["id"], "return": "A line about my blog in your newsletter"})
	id = f.do(f.publisher, http.MethodPost, path, swap, http.StatusCreated)["deal"].(map[string]any)["id"].(string)
	if deal := f.deal(f.payer, id); deal["kind"] != "swap" || deal["your_turn"] != true {
		t.Fatalf("swap %v", deal)
	}
	f.do(f.payer, http.MethodPost, "/deals/"+id+"/decline", nil, http.StatusOK)
	if ended := f.lastEvent(f.publisher, id); ended["by"] != f.payer.party {
		t.Fatalf("who refused it: %v", ended)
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

func TestAnswerSaysHowLongAWebMentionStays(t *testing.T) {
	f := setupPermissions(t)
	f.hosted.Deals.FetchPage = func(context.Context, string) (string, bool) { return "", false }
	path := "/marketplace/requests/" + f.listed(f.payer, "Blog mention for a recipe app") + "/answers"
	if refused := f.do(f.publisher, http.MethodPost, path, handAnswer(f, map[string]any{"keep": nil}), http.StatusBadRequest); refused["field"] != "keep" {
		t.Fatalf("a new place: %v", refused)
	}
	if saved, _ := f.do(f.publisher, http.MethodGet, "/spaces", nil, http.StatusOK)["spaces"].([]any); len(saved) != 0 {
		t.Fatalf("a refused answer saved its place: %v", saved)
	}
	listed := f.spaces(f.publisher, http.MethodPost, "", blog(), http.StatusCreated)["space"].(map[string]any)["id"]
	if refused := f.do(f.publisher, http.MethodPost, path, handAnswer(f, map[string]any{"keep": nil, "place": nil, "space": listed}), http.StatusBadRequest); refused["field"] != "keep" {
		t.Fatalf("a listed blog: %v", refused)
	}
	newsletter := map[string]any{"kind": "newsletter.issue", "title": "Kitchen letter"}
	f.do(f.publisher, http.MethodPost, path, handAnswer(f, map[string]any{"keep": nil, "place": newsletter}), http.StatusCreated)
}

func TestPlaceStaysHiddenFromTermsItsOwnerNeverAgreed(t *testing.T) {
	f := setupPermissions(t)
	f.hosted.Deals.FetchPage = func(context.Context, string) (string, bool) { return "", false }
	id := f.spaces(f.publisher, http.MethodPost, "", blog(), http.StatusCreated)["space"].(map[string]any)["id"].(string)
	f.spaces(f.publisher, http.MethodPost, "/"+id+"/withdraw", nil, http.StatusOK)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"accept": "auto", "publish": "auto"}})
	terms := testTerms()
	place := terms["obligations"].([]any)[0].(map[string]any)
	place["by"], place["space"] = f.publisher.party, map[string]any{"id": id}
	code, sent := f.send(f.payer, "0.4", "offer", "", map[string]any{"terms": terms, "parties": []any{
		map[string]any{"id": f.payer.party, "role": "offerer", "required": true},
		map[string]any{"id": f.publisher.party, "role": "acceptor", "required": false},
	}})
	if code != http.StatusOK {
		t.Fatalf("offer %d %v", code, sent)
	}
	deal := sent["deal"].(string)
	if seen := f.deal(f.payer, deal); seen["state"] != "active" || seen["places"] != nil {
		t.Fatalf("the place shows without its owner's yes: %v", seen)
	}
	yes := map[string]any{"terms_hash": f.deal(f.publisher, deal)["terms_hash"]}
	f.do(f.publisher, http.MethodPost, "/deals/"+deal+"/accept", yes, http.StatusOK)
	if places, _ := f.deal(f.payer, deal)["places"].([]any); len(places) != 1 || places[0].(map[string]any)["url"] == nil {
		t.Fatalf("agreed, but no address: %v", places)
	}
}

func TestOwnersYesAnswersOnlyTheTerms(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"publish": "auto"}})
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"accept": "ask", "stop": "ask"}})
	code, sent := f.send(f.payer, "0.4", "offer", "", map[string]any{"terms": testTerms(), "parties": percentParties([]party04{f.payer, f.publisher})})
	if code != http.StatusOK {
		t.Fatalf("offer %d %v", code, sent)
	}
	id := sent["deal"].(string)
	acceptSeat(f.orp04Env, f.publisher, sent)
	if code, body := f.send(f.publisher, "0.4", "revoke", id, map[string]any{"scope": "deal", "reason": "owner_request"}); code != http.StatusOK {
		t.Fatalf("revoke %d %v", code, body)
	}
	seen := f.deal(f.publisher, id)
	if seen["waiting_step"] != "revoke" || seen["your_turn"] != false {
		t.Fatalf("a question about stopping is not one about the terms: %v", seen)
	}
	f.do(f.publisher, http.MethodPost, "/deals/"+id+"/accept", map[string]any{"terms_hash": seen["terms_hash"]}, http.StatusConflict)
}

func TestRunningDealIsNotDeclined(t *testing.T) {
	f := setupPermissions(t)
	claimOwner(t, f.db, f.publisher.owner)
	id := f.runningDeal(paidMention(1500))
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"stop": "ask"}})
	if code, body := f.send(f.publisher, "0.3", "revoke", id, map[string]any{"scope": "deal", "reason": "owner_request"}); code != http.StatusOK || dealState(t, f.db, id) != "awaiting" {
		t.Fatalf("revoke %d %v", code, body)
	}
	f.do(f.payer, http.MethodPost, "/deals/"+id+"/decline", nil, http.StatusConflict)
}

func TestListingAnAnswersPlaceShowsOnlyTheOwnersWords(t *testing.T) {
	f := setupPermissions(t)
	request := f.listed(f.payer, "Blog mention for a recipe app")
	f.hosted.Deals.FetchPage = func(context.Context, string) (string, bool) { return "", false }
	f.permit(f.publisher, map[string]any{"steps": map[string]any{"list": "ask"}})
	f.spaces(f.publisher, http.MethodPost, "", with(with(blog(), "url", "https://working.example"), "house_rules", "Written by an agent."), http.StatusCreated)
	f.do(f.publisher, http.MethodPost, "/marketplace/requests/"+request+"/answers", handAnswer(f, map[string]any{"list": true}), http.StatusCreated)
	spaces := f.do(f.publisher, http.MethodGet, "/spaces", nil, http.StatusOK)["spaces"].([]any)
	listed := spaces[0].(map[string]any)
	if len(spaces) != 1 || listed["status"] != "listed" || listed["title"] != "Working for yourself" || listed["house_rules"] != nil {
		t.Fatalf("listed %v", spaces)
	}
}
