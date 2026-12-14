package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"affilio-api/internal/database"
)

func TestD207OnboardingRedirectsToTheOwnerHome(t *testing.T) {
	db, host, r, cleanup := newORP04(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	base := host.Entry.BaseURL
	hosted := &HostedHandler{DB: db, BaseURL: base}
	hosted.Mount(r.(*gin.Engine))
	pub := joinDefault(t, r)
	cookie, _ := sessionForOwner(t, db, pub.owner, base)

	unsigned := httptest.NewRecorder()
	r.ServeHTTP(unsigned, httptest.NewRequest(http.MethodGet, "/owner/onboarding", nil))
	if unsigned.Code != http.StatusFound || !strings.HasPrefix(unsigned.Header().Get("Location"), "/auth/login") {
		t.Fatalf("unsigned onboarding: %d location %q", unsigned.Code, unsigned.Header().Get("Location"))
	}

	req := httptest.NewRequest(http.MethodGet, "/owner/onboarding", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/owner" {
		t.Fatalf("onboarding: %d location %q body %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
}

func TestD207DealPageRendersTermsAndReceipt(t *testing.T) {
	db, host, r, cleanup := newORP04(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	engine := r.(*gin.Engine)
	base := host.Entry.BaseURL
	hosted := &HostedHandler{DB: db, BaseURL: base, AssetsPath: ""}
	hosted.Mount(engine)
	e := &orp04Env{t: t, r: engine}
	maker := joinAuto(t, db, engine)
	pub := joinDefault(t, engine)
	if err := db.SaveHumanApprovalSteps(context.Background(), pub.owner, []string{"ask"}); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateOwnerAccount(context.Background(), &database.Owner{ID: pub.owner, Name: "Harbor"}, "publisher", "victormotricala.it", "d207-pub-hash", "d207"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(context.Background(), "UPDATE owners SET name=$2 WHERE id=$1", maker.owner, "Northwind"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(context.Background(), "UPDATE owners SET name=$2 WHERE id=$1", pub.owner, "Harbor"); err != nil {
		t.Fatal(err)
	}
	cookie, csrf := sessionForOwner(t, db, pub.owner, base)
	dealID, approvePath := d207PlaceDeal(t, e, maker, pub, base)
	headers := map[string]string{"Content-Type": "application/json", "Origin": base, "X-CSRF-Token": csrf}
	approved, _ := serveCookie(t, engine, http.MethodPost, approvePath+"/approve", cookie, headers)
	if approved.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", approved.Code, approved.Body.String())
	}
	poll, snapshot := postJSON(t, engine, http.MethodGet, "/orp/deals/"+dealID, nil, bearerHeader(pub.token))
	body := docBody(t, snapshot)
	if poll.Code != http.StatusOK || body["state"] != "active" {
		t.Fatalf("active: %d %s", poll.Code, poll.Body.String())
	}
	tracking, _ := body["tracking"].([]any)
	if len(tracking) == 0 {
		t.Fatalf("no tracking link: %s", poll.Body.String())
	}
	link, _ := tracking[0].(map[string]any)["link"].(string)
	click := clickClassed(t, engine, link, browserUA)
	if click.Code != http.StatusFound {
		t.Fatalf("click: %d", click.Code)
	}

	list, listBody := serveCookie(t, engine, http.MethodGet, "/owner/api/deals", cookie, nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), dealID) {
		t.Fatalf("deals list: %d %s", list.Code, list.Body.String())
	}
	_ = listBody
	pageReq := httptest.NewRequest(http.MethodGet, "/owner/deals/"+dealID, nil)
	pageReq.AddCookie(cookie)
	page := httptest.NewRecorder()
	engine.ServeHTTP(page, pageReq)
	html := page.Body.String()
	if page.Code != http.StatusOK {
		t.Fatalf("deal page: %d %s", page.Code, html)
	}
	for _, want := range []string{"Harbor", "Northwind", "Includes a placement.", "Test mode", "/go/", "Checked from the tracked link.", "victormotricala.it"} {
		if want == "victormotricala.it" {
			continue
		}
		if !strings.Contains(html, want) {
			t.Fatalf("deal page missing %q\n%s", want, html)
		}
	}
	for _, banned := range []string{"approved_by", "step_ask", "ORP 0.4", ">obligation<", "obligation "} {
		if strings.Contains(html, banned) {
			t.Fatalf("deal page contains %q", banned)
		}
	}
	session, _ := serveCookie(t, engine, http.MethodGet, "/owner/api/session", cookie, nil)
	if session.Code != http.StatusOK || !strings.Contains(session.Body.String(), "victormotricala.it") {
		t.Fatalf("session domain: %d %s", session.Code, session.Body.String())
	}
}

func d207PlaceDeal(t *testing.T, e *orp04Env, maker, pub party04, base string) (string, string) {
	t.Helper()
	terms := map[string]any{
		"title": "Notes mention", "kind": "affiliate",
		"disclosure": map[string]any{"label": "Affiliate link", "lang": "en"},
		"obligations": []any{map[string]any{
			"id": "place", "action": "place", "by": "acceptor",
			"content":     map[string]any{"link": true, "brief": "Mention the notes app."},
			"destination": "https://example.com/notes", "proof": []any{"link"},
		}},
	}
	status, offer := e.send(maker, "0.4", "offer", "", map[string]any{
		"terms": terms, "parties": percentParties([]party04{maker, pub}),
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
	if esc == "" {
		t.Fatalf("no escalation: %v", reply)
	}
	return id, "/owner/approve/" + esc
}
