package handlers

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"affilio-api/internal/database"
)

func (f *permissionFixture) takeOver(p party04) party04 {
	f.t.Helper()
	agent := joinDefault(f.t, f.r)
	f.claimWith(p, agent)
	return agent
}

func (f *permissionFixture) claimWith(p, agent party04) {
	f.t.Helper()
	code := mintClaim(f.t, f.r, agent.token)
	if got := claimPost(f.t, f.r, f.hosted.BaseURL, code, f.cookies[p.owner].Value, f.csrf[p.owner]); got.Code != http.StatusSeeOther {
		f.t.Fatalf("claim: %d %s", got.Code, got.Body.String())
	}
}

func (f *permissionFixture) proposeAs(from, to party04, terms map[string]any) (int, map[string]any) {
	f.t.Helper()
	payer, publisher := f.payer, f.publisher
	f.payer, f.publisher = from, to
	defer func() { f.payer, f.publisher = payer, publisher }()
	return f.propose(terms)
}

func members(t *testing.T, f *permissionFixture, p party04) map[string]map[string]any {
	t.Helper()
	code, body := f.owner(p, http.MethodGet, "/session", nil)
	if code != http.StatusOK {
		t.Fatalf("session: %d %v", code, body)
	}
	out := map[string]map[string]any{}
	for _, raw := range body["members"].([]any) {
		member := raw.(map[string]any)
		out[member["owner_id"].(string)] = member
	}
	return out
}

func TestSecondAgentJoinsTheAccount(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"match": "off"}, "max_per_deal": usd(700)})
	second := f.takeOver(f.payer)

	got := members(t, f, f.payer)
	if len(got) != 2 || got[second.owner]["party"] != second.party || got[f.payer.owner]["current"] != true {
		t.Fatalf("account: %v", got)
	}
	p, err := f.db.LoadPermissions(context.Background(), second.owner, "")
	if err != nil || !p.Claimed || p.Modes.OfferMatch != database.ModeOff || p.Limits.MaxPerDealMinor == nil || *p.Limits.MaxPerDealMinor != 700 {
		t.Fatalf("the new agent does not follow the account: %+v %v", p, err)
	}

	for _, buyer := range []party04{f.payer, second} {
		code, body := f.proposeAs(buyer, f.publisher, paidMention(1500))
		if code != http.StatusOK {
			t.Fatalf("propose: %d %v", code, body)
		}
		f.accept(body["deal"].(string), docBody(t, body)["terms_hash"].(string))
	}
	items := f.approvals(f.payer)
	if len(items) != 2 {
		t.Fatalf("one sign-in shows %d questions: %v", len(items), items)
	}
	for _, item := range items {
		if code, body := f.owner(f.payer, http.MethodPost, "/approvals/"+item["id"].(string)+"/approve", map[string]any{"terms_hash": item["terms_hash"]}); code != http.StatusOK {
			t.Fatalf("approve for %v: %d %v", item["owner_id"], code, body)
		}
		id := item["deal_id"].(string)
		if state := dealState(t, f.db, id); state != "active" {
			t.Fatalf("approved deal is %s", state)
		}
		code, body := f.owner(f.payer, http.MethodGet, "/deals/"+id, nil)
		if deal, _ := body["deal"].(map[string]any); code != http.StatusOK || deal["owner_id"] != item["owner_id"] {
			t.Fatalf("deal of %v: %d %v", item["owner_id"], code, body)
		}
	}
	if _, body := f.owner(f.payer, http.MethodGet, "/deals", nil); len(body["deals"].([]any)) != 2 {
		t.Fatalf("deals: %v", body)
	}

	if code, body := f.owner(f.payer, http.MethodPut, "/permissions/paused", map[string]any{"paused": true}); code != http.StatusOK || len(body["agents"].([]any)) != 2 {
		t.Fatalf("pause: %d %v", code, body)
	}
	if p, err = f.db.LoadPermissions(context.Background(), second.owner, ""); err != nil || !p.Paused {
		t.Fatalf("the pause missed an agent: %+v %v", p, err)
	}

	if code, _ := f.owner(f.publisher, http.MethodPut, "/session/member", map[string]any{"owner_id": second.owner}); code != http.StatusNotFound {
		t.Fatalf("a stranger opened the agent: %d", code)
	}
	if code, body := f.owner(f.payer, http.MethodPut, "/session/member", map[string]any{"owner_id": second.owner}); code != http.StatusOK {
		t.Fatalf("switch: %d %v", code, body)
	}
	if got = members(t, f, f.payer); got[second.owner]["current"] != true {
		t.Fatalf("switched account: %v", got)
	}
	if got = members(t, f, f.publisher); len(got) != 1 {
		t.Fatalf("another person's account: %v", got)
	}
}

func TestSignInOpensTheWholeAccount(t *testing.T) {
	f := setupPermissions(t)
	second := f.takeOver(f.payer)
	ctx := context.Background()
	var o database.Owner
	if err := f.db.Pool.QueryRow(ctx, `SELECT issuer, subject FROM owners WHERE id=$1`, f.payer.owner).Scan(&o.Issuer, &o.Subject); err != nil {
		t.Fatal(err)
	}
	o.Email, o.Name = "new-address@example.com", "Person"
	if _, err := f.db.StartOwnerSession(ctx, o, "again", "csrf"); err != nil {
		t.Fatal(err)
	}
	signedIn, err := f.db.OwnerSession(ctx, "again")
	if err != nil || signedIn.ID != f.payer.owner {
		t.Fatalf("signed in as %+v %v", signedIn, err)
	}
	owners, err := f.db.AccountOwners(ctx, signedIn.ID)
	if err != nil || len(owners) != 2 || owners[1].ID != second.owner || owners[1].Subject != o.Subject {
		t.Fatalf("account: %+v %v", owners, err)
	}
	if n := countRows(t, f.db, `SELECT COUNT(*) FROM owners WHERE email=$1`, o.Email); n != 2 {
		t.Fatalf("%d agents know the new address", n)
	}
	if err = f.db.SetOwnerNotify(ctx, second.owner, "https://hooks.example/deal", "secret"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{f.payer.owner, second.owner} {
		if url, _, err := f.db.OwnerNotify(ctx, id); err != nil || url != "https://hooks.example/deal" {
			t.Fatalf("notices for %s go to %q %v", id, url, err)
		}
	}
}

func TestMonthlyLimitCoversTheAccount(t *testing.T) {
	f := setupPermissions(t)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"accept": "auto"}, "max_per_month": usd(2000)})
	second := f.takeOver(f.payer)
	ids := map[string]party04{}
	for _, buyer := range []party04{f.payer, second} {
		_, body := f.proposeAs(buyer, f.publisher, paidMention(1500))
		id, _ := body["deal"].(string)
		f.accept(id, docBody(t, body)["terms_hash"].(string))
		ids[id] = buyer
	}
	started := 0
	for id, buyer := range ids {
		f.activate(buyer, id)
		if dealState(t, f.db, id) == "active" {
			started++
		}
	}
	if started != 1 {
		t.Fatalf("%d deals started within a limit for one", started)
	}
}

func TestNobodyDealsWithTheirOwnAgent(t *testing.T) {
	f := setupPermissions(t)
	second := joinDefault(t, f.r)
	code, body := f.proposeAs(f.payer, second, paidMention(500))
	if code != http.StatusOK {
		t.Fatalf("propose: %d %v", code, body)
	}
	id, hash := body["deal"].(string), docBody(t, body)["terms_hash"].(string)
	if code, body = f.send(second, "0.3", "accept", id, map[string]any{"terms_hash": hash}); code != http.StatusOK {
		t.Fatalf("accept before the claim: %d %v", code, body)
	}
	f.claimWith(f.payer, second)
	f.permit(f.payer, map[string]any{"steps": map[string]any{"accept": "auto", "publish": "auto"}, "max_per_deal": usd(5000)})
	for _, p := range []party04{f.payer, second} {
		if code := f.activate(p, id); code != http.StatusForbidden {
			t.Fatalf("an agent started a deal with its own account: %d", code)
		}
	}
	for _, item := range f.approvals(f.payer) {
		code, body := f.owner(f.payer, http.MethodPost, "/approvals/"+item["id"].(string)+"/approve", map[string]any{"terms_hash": item["terms_hash"]})
		if code != http.StatusForbidden || body["reason"] != "own_deal" {
			t.Fatalf("a deal with oneself was approved: %d %v", code, body)
		}
	}
	if state := dealState(t, f.db, id); state == "active" {
		t.Fatal("a deal with oneself started")
	}
	if code, body := f.owner(f.payer, http.MethodGet, "/deals", nil); code != http.StatusOK || len(body["deals"].([]any)) != 2 {
		t.Fatalf("both sides of the deal: %d %v", code, body)
	}

	if code, body = f.proposeAs(f.payer, second, paidMention(600)); code != http.StatusForbidden || !strings.Contains(mustJSON(body), "with themselves") {
		t.Fatalf("a proposal to oneself was sent: %d %v", code, body)
	}
	if code, body = f.send(second, "0.3", "accept", id, map[string]any{"terms_hash": hash}); code != http.StatusForbidden || !strings.Contains(mustJSON(body), "with themselves") {
		t.Fatalf("a deal with oneself was accepted: %d %v", code, body)
	}
}

func TestSpacesOfTwoAgentsAreAnsweredApart(t *testing.T) {
	f := setupPermissions(t)
	second := f.takeOver(f.payer)
	for _, p := range []party04{f.payer, second} {
		code, body := f.send(p, "0.3", "space", "", map[string]any{"action": "put", "space": map[string]any{
			"id": "sp_same", "kind": "web.article", "platform": "web", "title": "Notes", "locator": "https://notes.example/a",
		}})
		if code != http.StatusOK && code != http.StatusAccepted {
			t.Fatalf("space: %d %v", code, body)
		}
	}
	items := f.approvals(f.payer)
	if len(items) != 2 {
		t.Fatalf("questions: %v", items)
	}
	answer := map[string]any{"terms_hash": items[0]["terms_hash"]}
	if code, _ := f.owner(f.payer, http.MethodPost, "/approvals/sp_same/approve", answer); code != http.StatusConflict {
		t.Fatalf("an unclear answer was taken: %d", code)
	}
	if code, body := f.owner(f.payer, http.MethodPost, "/approvals/sp_same/approve?owner_id="+second.owner, answer); code != http.StatusOK {
		t.Fatalf("approve: %d %v", code, body)
	}
	if left := f.onlyApproval(f.payer); left["owner_id"] != f.payer.owner {
		t.Fatalf("the other agent was answered: %v", left)
	}
}

func TestOlderSessionFollowsTheFirstClaim(t *testing.T) {
	entry, r := trustHost(t)
	personID, cookie, csrf := personOwner(t, entry.DB, "person-two-agents")
	parties := map[string]bool{}
	for range 2 {
		token, party := joinParty(t, r)
		if got := claimPost(t, r, entry.BaseURL, mintClaim(t, r, token), cookie, csrf); got.Code != http.StatusSeeOther {
			t.Fatalf("claim %d %s", got.Code, got.Body.String())
		}
		parties[ownerOfParty(party)] = true
	}
	for owner := range parties {
		owners, err := entry.DB.AccountOwners(context.Background(), owner)
		if err != nil || len(owners) != 2 || !parties[owners[0].ID] || !parties[owners[1].ID] || owners[0].Subject != "person-two-agents" {
			t.Fatalf("account: %+v %v", owners, err)
		}
	}
	if owners, err := entry.DB.AccountOwners(context.Background(), personID); err != nil || len(owners) != 1 {
		t.Fatalf("emptied account: %+v %v", owners, err)
	}
}
