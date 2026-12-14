package handlers

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestJoinedSignupUsesContactEmailOnlyForPlaceholder(t *testing.T) {
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	entry := &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080", AddressKey: testAddressKey}
	r := mountORP(entry, &ORPHost{Entry: entry})
	for _, tc := range []struct{ role, existing, want string }{
		{"maker", "", "maker@example.test"},
		{"publisher", "established@example.test", "established@example.test"},
	} {
		token, party := joinParty(t, r)
		ownerID := ownerOfParty(party)
		if tc.existing != "" {
			if _, err := db.Pool.Exec(context.Background(), `UPDATE owners SET email=$2 WHERE id=$1`, ownerID, tc.existing); err != nil {
				t.Fatal(err)
			}
		}
		rec, _ := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", map[string]any{
			"role": tc.role, "name": "Example", "email": tc.role + "@example.test",
			"domain": "notes.example.test", "categories": map[string][]string{"publisher": {"developer.tools"}}[tc.role],
		}, bearerHeader(token))
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s signup: status=%d", tc.role, rec.Code)
		}
		due, err := db.OwnersDueForDigest(context.Background(), time.Now(), 10)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, owner := range due {
			if owner.ID == ownerID && owner.Email == tc.want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%s party is not due for digest at the expected contact email", tc.role)
		}
	}
}
