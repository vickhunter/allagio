package handlers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"affilio-api/internal/database"
)

func TestD207Proof(t *testing.T) {
	if os.Getenv("AFFILIO_D207_PROOF") != "1" {
		t.Skip("set AFFILIO_D207_PROOF=1 to capture the owner-home proof")
	}
	if _, err := os.Stat("/tmp/d207-proof.mjs"); err != nil {
		t.Skip("proof script is not on this machine")
	}
	db, host, r, cleanup := newORP04(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	engine := r.(*gin.Engine)
	baseURL := host.Entry.BaseURL
	root := orpRepoRoot(t)
	headAssets := filepath.Join(root, "affilio-wp", "admin", "build")
	baseAssets := d207BaseAssets(t, root)
	hosted := &HostedHandler{DB: db, BaseURL: baseURL, AssetsPath: headAssets}
	if err := hosted.LoadWorkspace(); err != nil {
		t.Fatal(err)
	}
	hosted.Mount(engine)
	head := httptest.NewServer(engine)
	defer head.Close()

	baseEngine := gin.New()
	baseHosted := &HostedHandler{DB: db, BaseURL: baseURL, AssetsPath: baseAssets}
	if err := baseHosted.LoadWorkspace(); err != nil {
		t.Fatal(err)
	}
	baseHosted.Mount(baseEngine)
	baseSrv := httptest.NewServer(baseEngine)
	defer baseSrv.Close()

	maker := joinAuto(t, db, engine)
	pub := joinDefault(t, engine)
	if err := db.SaveHumanApprovalSteps(context.Background(), pub.owner, []string{"ask"}); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateOwnerAccount(context.Background(), &database.Owner{ID: pub.owner, Name: "Harbor"}, "publisher", "victormotricala.it", "d207-proof-pub", "d207p"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(context.Background(), "UPDATE owners SET name=$2 WHERE id=$1", maker.owner, "Northwind"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(context.Background(), "UPDATE owners SET name=$2 WHERE id=$1", pub.owner, "Harbor"); err != nil {
		t.Fatal(err)
	}
	cookie, csrf := sessionForOwner(t, db, pub.owner, baseURL)
	e := &orp04Env{t: t, r: engine}
	dealID, approvePath := d207PlaceDeal(t, e, maker, pub, baseURL)
	headers := map[string]string{"Content-Type": "application/json", "Origin": baseURL, "X-CSRF-Token": csrf}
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

	quiet := joinDefault(t, engine)
	if err := db.CreateOwnerAccount(context.Background(), &database.Owner{ID: quiet.owner, Name: "Quiet"}, "publisher", "quiet.example", "d207-proof-empty", "d207e"); err != nil {
		t.Fatal(err)
	}
	emptyCookie, _ := sessionForOwner(t, db, quiet.owner, baseURL)

	out := "/opt/cursor/artifacts/d207-proof"
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	d207Replay(t, head.URL, cookie, dealID, out)

	payload := fmt.Sprintf(`{"out":%q,"head":%q,"base":%q,"dealPath":%q,"domain":"victormotricala.it","owner":{"name":%q,"value":%q},"empty":{"name":%q,"value":%q}}`,
		out, head.URL, baseSrv.URL, "/owner/deals/"+dealID, cookie.Name, cookie.Value, emptyCookie.Name, emptyCookie.Value)
	cmd := exec.Command("node", "/tmp/d207-proof.mjs")
	cmd.Stdin = strings.NewReader(payload)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

func d207BaseAssets(t *testing.T, root string) string {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("git", "archive", "3b41b1c6", "affilio-wp/admin/build")
	cmd.Dir = root
	tar := exec.Command("tar", "-x", "-C", dir)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	tar.Stdin = pipe
	if err = tar.Start(); err != nil {
		t.Fatal(err)
	}
	if err = cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if err = tar.Wait(); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "affilio-wp", "admin", "build")
}

func d207Replay(t *testing.T, origin string, cookie *http.Cookie, dealID, out string) {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var b strings.Builder
	for _, path := range []string{"/owner/onboarding", "/owner/api/deals", "/owner/deals/" + dealID} {
		req, err := http.NewRequest(http.MethodGet, origin+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(cookie)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		fmt.Fprintf(&b, "GET %s\nCookie: [redacted]\n-> %d\n", path, resp.StatusCode)
		if loc := resp.Header.Get("Location"); loc != "" {
			fmt.Fprintf(&b, "Location: %s\n", loc)
		}
		b.WriteString("\n")
	}
	if err := os.WriteFile(filepath.Join(out, "replay.log"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
