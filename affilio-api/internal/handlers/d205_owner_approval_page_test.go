package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestOwnerApproveReturnPath(t *testing.T) {
	allowed := []string{
		"/owner/approve/esc_abcdefghijkl",
		"/owner/approve/esc_abcdefghijkl?ref=1",
	}
	for _, raw := range allowed {
		if _, ok := loginReturnPathAllowed(raw); !ok {
			t.Fatalf("refused approval return %s", raw)
		}
	}
	refused := []string{
		"/owner/approve/esc_short",
		"/owner/approve/esc_abcdefghijkl/approve",
		"/owner/approve/esc_abcdefghijkl/deny",
		"/owner/approve/ESC_abcdefghijkl",
		"/owner/approve/esc_abcdefghijkl#x",
		"https://evil.example/owner/approve/esc_abcdefghijkl",
		"//evil.example/owner/approve/esc_abcdefghijkl",
	}
	for _, raw := range refused {
		if _, ok := loginReturnPathAllowed(raw); ok {
			t.Fatalf("allowed unsafe approval return %s", raw)
		}
	}
}

func TestOwnerApproveLoginReturnsToTheSamePage(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	_, r, server := hostedTestServer(t, db)
	defer server.Close()
	const back = "/owner/approve/esc_abcdefghijkl"
	start := httptest.NewRecorder()
	r.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/auth/login?return_to="+url.QueryEscape(back), nil))
	if start.Code != http.StatusFound {
		t.Fatalf("login start: %d %s", start.Code, start.Body)
	}
	loginURL, err := url.Parse(start.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	callback := httptest.NewRequest(http.MethodGet, "/auth/callback?code=valid-code&state="+url.QueryEscape(loginURL.Query().Get("state")), nil)
	for _, cookie := range start.Result().Cookies() {
		callback.AddCookie(cookie)
	}
	done := httptest.NewRecorder()
	r.ServeHTTP(done, callback)
	if done.Code != http.StatusFound || done.Header().Get("Location") != back {
		t.Fatalf("login return: %d %s", done.Code, done.Header().Get("Location"))
	}
}

func TestD205OwnerApprovalBrowser(t *testing.T) {
	if os.Getenv("AFFILIO_WORKSPACE_BROWSER") != "1" {
		t.Skip("set AFFILIO_WORKSPACE_BROWSER=1 to run the approval page in a browser")
	}
	db, host, r, cleanup := newORP04(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	engine := r.(*gin.Engine)
	server := httptest.NewUnstartedServer(engine)
	server.Start()
	defer server.Close()
	base := server.URL
	host.Entry.BaseURL = base
	assets := os.Getenv("AFFILIO_WORKSPACE_ASSETS")
	if assets == "" {
		assets = filepath.Join("..", "..", "..", "affilio-wp", "admin", "build")
	}
	hosted := &HostedHandler{DB: db, BaseURL: base, LoopbackURL: base, AssetsPath: assets, Login: &fakeOwnerLogin{}}
	if err := hosted.LoadWorkspace(); err != nil {
		t.Fatal(err)
	}
	hosted.Mount(engine)

	e := &orp04Env{t: t, r: engine}
	maker := joinAuto(t, db, engine)
	pub := joinDefault(t, engine)
	if err := db.SaveHumanApprovalSteps(context.Background(), pub.owner, []string{"ask"}); err != nil {
		t.Fatal(err)
	}
	ownerCookie, _ := sessionForOwner(t, db, pub.owner, base)
	wrongCookie, _ := sessionForOwner(t, db, maker.owner, base)
	approveID, approvePath := d205WaitingDeal(t, e, maker, pub, base)
	denyID, denyPath := d205WaitingDeal(t, e, maker, pub, base)
	lister := joinDefault(t, engine)
	if _, err := db.Pool.Exec(context.Background(), "UPDATE owners SET name=$2 WHERE id=$1", maker.owner, "Northwind"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(context.Background(), "UPDATE owners SET name=$2 WHERE id=$1", pub.owner, "Harbor"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(context.Background(), "UPDATE owners SET name=$2 WHERE id=$1", lister.owner, "Northwind"); err != nil {
		t.Fatal(err)
	}
	listingOwner, _ := sessionForOwner(t, db, lister.owner, base)
	_, listingPath := d205WaitingListing(t, e, lister, base)
	expiredEsc, expiredPath := d205WaitingListing(t, e, lister, base)
	if _, err := db.Pool.Exec(context.Background(), `
UPDATE orp_offers
SET waiting = jsonb_set(waiting, '{expires}', to_jsonb('2000-01-01T00:00:00Z'::text), true)
WHERE waiting->>'escalation' = $1`, expiredEsc); err != nil {
		t.Fatal(err)
	}

	fixture := map[string]any{
		"base":         base,
		"owner":        map[string]string{"name": ownerCookie.Name, "value": ownerCookie.Value},
		"wrong":        map[string]string{"name": wrongCookie.Name, "value": wrongCookie.Value},
		"listingOwner": map[string]string{"name": listingOwner.Name, "value": listingOwner.Value},
		"approvePath":  approvePath,
		"approveDeal":  approveID,
		"denyPath":     denyPath,
		"denyDeal":     denyID,
		"denyBearer":   pub.token,
		"bearer":       pub.token,
		"listingPath":  listingPath,
		"expiredPath":  expiredPath,
		"screenshots":  os.Getenv("AFFILIO_APPROVAL_SCREENSHOTS"),
	}
	body, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join("..", "..", "..", "affilio-wp", "e2e", "approve-page.mjs"))
	cmd.Stdin = bytes.NewReader(body)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("approval browser: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), `"state":"active"`) || strings.Count(string(output), `"state":"active"`) != 1 {
		t.Fatalf("poll proof: %s", output)
	}
	t.Log(string(output))
}

func d205WaitingDeal(t *testing.T, e *orp04Env, maker, pub party04, base string) (string, string) {
	t.Helper()
	status, offer := e.send(maker, "0.4", "offer", "", map[string]any{
		"terms": shareTerms04(), "parties": percentParties([]party04{maker, pub}),
	})
	if status != http.StatusOK {
		t.Fatalf("offer: %d %v", status, offer)
	}
	id := offer["deal"].(string)
	code, reply := e.send(pub, "0.4", "accept", id, map[string]any{"terms_hash": docBody(t, offer)["terms_hash"]})
	if code != http.StatusOK {
		t.Fatalf("accept: %d %v", code, reply)
	}
	esc := d203Waiting(t, reply, base)
	return id, "/owner/approve/" + esc
}

func d205WaitingListing(t *testing.T, e *orp04Env, maker party04, base string) (string, string) {
	t.Helper()
	code, reply := e.send(maker, "0.4", "offer", "", map[string]any{"terms": shareTerms04()})
	if code != http.StatusOK {
		t.Fatalf("listing: %d %v", code, reply)
	}
	esc := d203Waiting(t, reply, base)
	if esc == "" {
		t.Fatalf("listing has no escalation: %v", reply)
	}
	return esc, "/owner/approve/" + esc
}
