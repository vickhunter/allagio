package handlers

import (
	"context"
	"maps"
	"net/http"
	"sync"
	"testing"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"
)

func (f *permissionFixture) setAgentChoice(p party04, step, choice string) {
	f.t.Helper()
	paused := choice == "paused"
	if paused {
		choice = "auto"
	}
	path := "/agents/" + f.grantID(p) + "/permissions"
	f.do(p, http.MethodPut, path, map[string]any{"steps": map[string]any{step: choice}}, http.StatusOK)
	f.do(p, http.MethodPut, "/permissions/paused", map[string]any{"paused": paused}, http.StatusOK)
}

func TestDeclineFollowsCounterUnlessTheOwnerAnswers(t *testing.T) {
	f := setupPermissions(t)
	for _, choice := range []string{"ask", "off", "paused"} {
		code, body := f.propose(paidMention(1500))
		if code != http.StatusOK {
			t.Fatalf("propose: %d %v", code, body)
		}
		id := body["deal"].(string)
		f.setAgentChoice(f.publisher, "counter", choice)
		code, reply := f.send(f.publisher, "0.3", "decline", id, map[string]any{})
		if choice == "ask" {
			if code != http.StatusOK || dealState(t, f.db, id) != "declined" {
				t.Errorf("ask: %d %v", code, reply)
			}
			continue
		}
		if code != http.StatusForbidden || orpCode(reply) != "step_off" || dealState(t, f.db, id) != "proposed" {
			t.Errorf("%s: decline returned %d, state %s", choice, code, dealState(t, f.db, id))
			continue
		}
		f.do(f.publisher, http.MethodPost, "/deals/"+id+"/decline", nil, http.StatusOK)
	}
	if acts := f.acts(f.publisher); len(acts) != 1 || acts[0]["step"] != "decline" {
		t.Fatalf("agent actions: %v", steps(acts))
	}
}

func TestOwnerCanUndoWhileAgentsArePaused(t *testing.T) {
	f := setupPermissions(t)
	_, body := f.propose(paidMention(1500))
	if err := f.db.SetAgentsPaused(context.Background(), f.payer.owner, true); err != nil {
		t.Fatal(err)
	}
	f.undo(f.payer, f.acts(f.payer)[0], http.StatusOK)
	if dealState(t, f.db, body["deal"].(string)) != "declined" {
		t.Fatal("proposal still open")
	}
}

func TestMatchChoiceAppliesToAgentSearchOnly(t *testing.T) {
	f := setupPermissions(t)
	query := map[string]any{"text": "newsletter about cooking"}
	for _, choice := range []string{"ask", "off", "paused"} {
		want := http.StatusForbidden
		if choice == "ask" {
			want = http.StatusOK
		}
		f.setAgentChoice(f.payer, "match", choice)
		check := func(action string, code int, body map[string]any) {
			t.Helper()
			if code != want || (want == http.StatusForbidden && orpCode(body) != "step_off") {
				t.Errorf("%s %s: %d", choice, action, code)
			}
			if code == http.StatusForbidden {
				if err := orp.ValidateAgainst(schemaPath(t, "messages/error.schema.json"), body); err != nil {
					t.Errorf("%s: %v", action, err)
				}
			}
		}
		for _, kind := range []string{"offers", "spaces"} {
			code, body := f.send(f.payer, "0.3", "discover", "", map[string]any{"want": kind, "query": "cooking"})
			check(kind, code, body)
		}
		rec, body := postJSON(t, f.r, http.MethodPost, "/orp/suggest", query, bearerHeader(f.payer.token))
		check("suggest", rec.Code, body)
	}
	if rec, _ := postJSON(t, f.r, http.MethodPost, "/orp/suggest", query, nil); rec.Code != http.StatusOK {
		t.Fatalf("public suggest: %d", rec.Code)
	}
}

func TestDealBearerTightensOnlyItsEffectiveChoices(t *testing.T) {
	f := setupPermissions(t)
	ctx := context.Background()
	app := f.connectApp(f.payer, "maker deals")
	id := f.grantID(app)
	limit := int64(1500)
	own := database.AgentPermissions{
		Steps:  map[string]string{"accept": "auto", "counter": "off"},
		Limits: database.PermissionLimits{Currency: "USD", MaxPerDealMinor: &limit},
	}
	if err := f.db.SaveAgentPermissions(ctx, f.payer.owner, id, own); err != nil {
		t.Fatal(err)
	}
	auth := bearerHeader(app.token)
	rec, body := postJSON(t, f.r, http.MethodGet, "/v1/step-modes", nil, auth)
	if rec.Code != http.StatusOK || modeMap(t, body)["accept"] != "auto" {
		t.Errorf("GET: %d %v", rec.Code, body)
	}
	rec, _ = postJSON(t, f.r, http.MethodPut, "/v1/step-modes", map[string]string{"counter": "ask"}, auth)
	if rec.Code != http.StatusForbidden {
		t.Errorf("looser counter: %d", rec.Code)
	}
	rec, body = postJSON(t, f.r, http.MethodPut, "/v1/step-modes", map[string]string{"accept": "ask", "propose": "off"}, auth)
	if rec.Code != http.StatusOK || modeMap(t, body)["accept"] != "ask" || modeMap(t, body)["counter"] != "off" {
		t.Errorf("PUT: %d %v", rec.Code, body)
	}
	saved, err := f.db.AgentPermissions(ctx, f.payer.owner, id)
	want := map[string]string{"accept": "ask", "propose": "off", "counter": "off"}
	if err != nil || !maps.Equal(saved.Steps, want) || saved.Limits.MaxPerDealMinor == nil || *saved.Limits.MaxPerDealMinor != limit {
		t.Errorf("saved: %+v %v", saved, err)
	}
	rec, body = postJSON(t, f.r, http.MethodGet, "/v1/step-modes", nil, bearerHeader(f.payer.token))
	if rec.Code != http.StatusOK || modeMap(t, body)["propose"] != "auto" || modeMap(t, body)["counter"] != "auto" {
		t.Errorf("other agent: %d %v", rec.Code, body)
	}
	if err := f.db.SetAgentsPaused(ctx, f.payer.owner, true); err != nil {
		t.Fatal(err)
	}
	rec, body = postJSON(t, f.r, http.MethodGet, "/v1/step-modes", nil, auth)
	if rec.Code != http.StatusOK || modeMap(t, body)["accept"] != "off" || modeMap(t, body)["revoke"] != "auto" {
		t.Errorf("paused GET: %d %v", rec.Code, body)
	}
	rec, _ = postJSON(t, f.r, http.MethodPut, "/v1/step-modes", map[string]string{"accept": "ask"}, auth)
	if rec.Code != http.StatusForbidden {
		t.Errorf("paused PUT: %d", rec.Code)
	}
}

func TestAgentWithOnlyALimitKeepsItWhenTighteningAStep(t *testing.T) {
	f := setupPermissions(t)
	ctx := context.Background()
	id := f.grantID(f.payer)
	limit := int64(2000)
	own := database.AgentPermissions{Limits: database.PermissionLimits{Currency: "USD", MaxPerMonthMinor: &limit}}
	if err := f.db.SaveAgentPermissions(ctx, f.payer.owner, id, own); err != nil {
		t.Fatal(err)
	}
	rec, body := postJSON(t, f.r, http.MethodPut, "/v1/step-modes", map[string]string{"counter": "ask"}, bearerHeader(f.payer.token))
	if rec.Code != http.StatusOK || modeMap(t, body)["counter"] != "ask" {
		t.Fatalf("PUT: %d %v", rec.Code, body)
	}
	saved, err := f.db.AgentPermissions(ctx, f.payer.owner, id)
	if err != nil || saved.Limits.MaxPerMonthMinor == nil || *saved.Limits.MaxPerMonthMinor != limit {
		t.Fatalf("monthly limit: %+v %v", saved, err)
	}
}

func TestAgentRepeatingAutoDoesNotOutlastTheOwnersLaterAsk(t *testing.T) {
	f := setupPermissions(t)
	auth := bearerHeader(f.payer.token)
	if rec, body := postJSON(t, f.r, http.MethodPut, "/v1/step-modes", map[string]string{"counter": "auto"}, auth); rec.Code != http.StatusOK {
		t.Fatalf("PUT: %d %v", rec.Code, body)
	}
	f.permit(f.payer, map[string]any{"steps": map[string]any{"counter": "ask"}})
	if _, body := postJSON(t, f.r, http.MethodGet, "/v1/step-modes", nil, auth); modeMap(t, body)["counter"] != "ask" {
		t.Fatalf("in force: %v", body)
	}
}

func TestConcurrentAgentChangesKeepBothChoices(t *testing.T) {
	f := setupPermissions(t)
	auth := bearerHeader(f.payer.token)
	var ready, done sync.WaitGroup
	ready.Add(2)
	f.hosted.Deals.Entry.beforeJoinBearer = func() { ready.Done(); ready.Wait() }
	for _, step := range []string{"propose", "counter"} {
		done.Add(1)
		go func() {
			defer done.Done()
			rec, _ := postJSON(t, f.r, http.MethodPut, "/v1/step-modes", map[string]string{step: "off"}, auth)
			if rec.Code != http.StatusOK {
				t.Errorf("%s: %d", step, rec.Code)
			}
		}()
	}
	done.Wait()
	_, body := postJSON(t, f.r, http.MethodGet, "/v1/step-modes", nil, auth)
	modes := modeMap(t, body)
	if modes["propose"] != "off" || modes["counter"] != "off" {
		t.Fatalf("modes: %v", modes)
	}
}

func TestPayoutAskAllowsOnlyChainReports(t *testing.T) {
	f := setupPermissions(t)
	for _, chain := range []bool{false, true} {
		terms := newsletterTerms(t)
		if chain {
			if err := f.db.SetORPPayoutWallet(context.Background(), f.publisher.owner, "eip155:8453", chainTestWallet); err != nil {
				t.Fatal(err)
			}
			for _, raw := range terms["obligations"].([]any) {
				if o := raw.(map[string]any); o["action"] == "pay" {
					o["rail"] = "usdc.base"
				}
			}
		}
		id := f.runningDeal(terms)
		f.report(id, map[string]any{})
		f.do(f.payer, http.MethodPost, "/deals/"+id+"/confirm", map[string]any{"obligation": "placement", "ran": true}, http.StatusOK)
		path := "/orp/payouts/" + f.payment(f.payer, id)["id"].(string) + "/sent"
		rec, body := postJSON(t, f.r, http.MethodPost, path, map[string]any{"ref": chainTestTx}, bearerHeader(f.payer.token))
		if chain {
			if rec.Code != http.StatusOK {
				t.Errorf("chain report: %d %v", rec.Code, body)
			}
		} else if rec.Code != http.StatusForbidden || body["reason"] != "owner_approval" || body["owner_approval_url"] != f.hosted.BaseURL+"/owner/settings" || f.payment(f.payer, id)["state"] != "payable" {
			t.Errorf("owner decision: %d, state %v", rec.Code, f.payment(f.payer, id)["state"])
		}
	}
}
