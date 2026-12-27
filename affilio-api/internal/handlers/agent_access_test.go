package handlers

import (
	"context"
	"net/http"
	"testing"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/services"
)

func TestAgentAccessFollowsItsOwner(t *testing.T) {
	f := setupPermissions(t)
	ctx := context.Background()
	day := 24 * time.Hour
	agent := joinDefault(t, f.r)
	daysLeft := func() int {
		t.Helper()
		var ends time.Time
		if err := f.db.Pool.QueryRow(ctx, `SELECT expires_at FROM agent_join_tokens WHERE token_hash=$1`, services.HashAPIKey(agent.token)).Scan(&ends); err != nil {
			t.Fatal(err)
		}
		return int(time.Until(ends).Round(time.Hour) / day)
	}
	move := func(by string) {
		t.Helper()
		if _, err := f.db.Pool.Exec(ctx, `UPDATE agent_join_tokens SET expires_at=NOW()+$2::interval WHERE token_hash=$1`, services.HashAPIKey(agent.token), by); err != nil {
			t.Fatal(err)
		}
	}
	use := func() int {
		rec, _ := postJSON(t, f.r, http.MethodGet, "/v1/agent-tokens", nil, bearerHeader(agent.token))
		return rec.Code
	}

	move("2 days")
	if code := use(); code != http.StatusOK || daysLeft() != 2 {
		t.Fatalf("an agent without a person: %d, %d days left", code, daysLeft())
	}
	f.claimWith(f.payer, agent)
	if daysLeft() != database.AgentAccessDays {
		t.Fatalf("after the takeover: %d days left", daysLeft())
	}
	move("5 days")
	if code := use(); code != http.StatusOK || daysLeft() != database.AgentAccessDays {
		t.Fatalf("after use: %d, %d days left", code, daysLeft())
	}

	move("-1 day")
	if code := use(); code != http.StatusUnauthorized {
		t.Fatalf("access ran out, got %d", code)
	}
	var id string
	_, body := f.owner(f.payer, http.MethodGet, "/permissions", nil)
	for _, raw := range body["agents"].([]any) {
		if item := raw.(map[string]any); item["owner_id"] == agent.owner {
			id = item["id"].(string)
		}
	}
	if id == "" {
		t.Fatalf("the agent is gone from permissions: %v", body)
	}
	if code, _ := f.owner(f.publisher, http.MethodPost, "/agents/"+id+"/reconnect", nil); code != http.StatusNotFound {
		t.Fatalf("a stranger let it back in: %d", code)
	}
	if code, body := f.owner(f.payer, http.MethodPost, "/agents/"+id+"/reconnect", nil); code != http.StatusOK {
		t.Fatalf("reconnect: %d %v", code, body)
	}
	if code := use(); code != http.StatusOK {
		t.Fatalf("after the owner let it back in: %d", code)
	}

	if code, _ := f.owner(f.publisher, http.MethodPost, "/agents/"+id+"/disconnect", nil); code != http.StatusNotFound {
		t.Fatalf("a stranger disconnected it: %d", code)
	}
	if code, body := f.owner(f.payer, http.MethodPost, "/agents/"+id+"/disconnect", nil); code != http.StatusOK {
		t.Fatalf("disconnect: %d %v", code, body)
	}
	if code := use(); code != http.StatusUnauthorized {
		t.Fatalf("after disconnect: %d", code)
	}
	if code, _ := f.owner(f.payer, http.MethodPost, "/agents/"+id+"/reconnect", nil); code != http.StatusNotFound {
		t.Fatalf("a disconnected agent came back: %d", code)
	}
}
