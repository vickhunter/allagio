package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestD217Proof(t *testing.T) {
	if os.Getenv("AFFILIO_D217_PROOF") != "1" {
		t.Skip("set AFFILIO_D217_PROOF=1 to capture the deal payout proof")
	}
	if _, err := os.Stat("/tmp/d217-proof.mjs"); err != nil {
		t.Skip("proof script is not on this machine")
	}
	db, host, r, cleanup := newORP04(t)
	defer cleanup()
	gin.SetMode(gin.TestMode)
	host.Entry.PendingDiscoverySet = true
	host.Entry.PendingDiscovery = true
	engine := r.(*gin.Engine)
	baseURL := host.Entry.BaseURL
	root := orpRepoRoot(t)
	headAssets := filepath.Join(root, "affilio-wp", "admin", "build")
	baseAssets := d217BaseAssets(t, root)
	hosted := &HostedHandler{DB: db, BaseURL: baseURL, AssetsPath: headAssets, PendingDiscovery: true, PendingDiscoverySet: true}
	if err := hosted.LoadWorkspace(); err != nil {
		t.Fatal(err)
	}
	hosted.Mount(engine)
	headSrv := httptest.NewServer(engine)
	defer headSrv.Close()

	baseEngine := gin.New()
	baseHosted := &HostedHandler{DB: db, BaseURL: baseURL, AssetsPath: baseAssets}
	if err := baseHosted.LoadWorkspace(); err != nil {
		t.Fatal(err)
	}
	baseHosted.Mount(baseEngine)
	baseSrv := httptest.NewServer(baseEngine)
	defer baseSrv.Close()

	makerToken, maker := joinParty(t, engine)
	pubToken, publisher := joinParty(t, engine)
	makerID, makerKey := createTestMaker(t, db)
	makerOwner := ownerOfParty(maker)
	if _, err := db.Pool.Exec(context.Background(), "UPDATE owners SET maker_id=$1, name=$3 WHERE id=$2", makerID, makerOwner, "Northwind"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(context.Background(), "UPDATE owners SET name=$2 WHERE id=$1", ownerOfParty(publisher), "Harbor"); err != nil {
		t.Fatal(err)
	}
	setPlacementPublish(t, db, makerOwner, "auto")
	setPlacementPublish(t, db, ownerOfParty(publisher), "auto")
	cookie, csrf := sessionForOwner(t, db, makerOwner, baseURL)

	placeTerms := testTerms()
	placeTerms["title"] = "Notes mention"
	placeRec, listed := postJSON(t, engine, http.MethodPost, "/orp", orpEnvelope("offer", "m_d217_proof_place", maker, map[string]any{"terms": placeTerms}), bearerHeader(makerToken))
	if placeRec.Code != http.StatusOK || listed["type"] != "offer" {
		t.Fatalf("place offer: %d %s", placeRec.Code, placeRec.Body)
	}
	placeOffer := listed["body"].(map[string]any)
	placeRec, accepted := postJSON(t, engine, http.MethodPost, "/orp", orpEnvelope("accept", "m_d217_proof_place_ok", publisher, map[string]any{"offer": placeOffer["id"], "terms_hash": placeOffer["terms_hash"]}), bearerHeader(pubToken))
	if placeRec.Code != http.StatusOK || accepted["type"] != "deal" {
		t.Fatalf("place accept: %d %s", placeRec.Code, placeRec.Body)
	}
	placeID := accepted["deal"].(string)

	terms := paidTerms("")
	terms["title"] = "Notes commission"
	ops := terms["obligations"].([]any)
	ops[1] = map[string]any{"id": "commission", "action": "pay", "by": "offerer", "per": "conversion", "rate_bps": 2000}
	payRec, listed := postJSON(t, engine, http.MethodPost, "/orp", orpEnvelope("offer", "m_d217_proof_pay", maker, map[string]any{"terms": terms}), bearerHeader(makerToken))
	if payRec.Code != http.StatusOK || listed["type"] != "offer" {
		t.Fatalf("pay offer: %d %s", payRec.Code, payRec.Body)
	}
	payOffer := listed["body"].(map[string]any)
	payRec, accepted = postJSON(t, engine, http.MethodPost, "/orp", orpEnvelope("accept", "m_d217_proof_pay_ok", publisher, map[string]any{"offer": payOffer["id"], "terms_hash": payOffer["terms_hash"]}), bearerHeader(pubToken))
	if payRec.Code != http.StatusOK || accepted["type"] != "deal" {
		t.Fatalf("pay accept: %d %s", payRec.Code, payRec.Body)
	}
	payID := accepted["deal"].(string)
	payRec, active := postJSON(t, engine, http.MethodPost, "/orp/deals/"+payID+"/activate", nil, bearerHeader(pubToken))
	if payRec.Code != http.StatusOK || active["body"].(map[string]any)["state"] != "active" {
		t.Fatalf("activate: %d %s", payRec.Code, payRec.Body)
	}
	clickForDeal(t, engine, payID, pubToken)
	payRec, result := postJSON(t, engine, http.MethodPost, "/v1/deals/"+payID+"/conversions/simulate", map[string]any{"client_id": "d217-proof-order", "amount_minor": 6000, "currency": "EUR"}, map[string]string{"X-Maker-Key": makerKey})
	if payRec.Code != http.StatusCreated || result["amount_minor"] != float64(1200) {
		t.Fatalf("simulate: %d %s", payRec.Code, payRec.Body)
	}
	assertOwnerPayout(t, engine, cookie, payID, "pending")
	assertOwnerPayout(t, engine, cookie, placeID, "none")

	created := ownerJSON(t, hosted, engine, cookie, csrf, http.MethodPost, "/owner/api/products", map[string]any{
		"name": "Notes", "website_url": "https://example.com/notes", "tagline": "A notes app",
	})
	if created.Code != http.StatusOK {
		t.Fatalf("product: %d %s", created.Code, created.Body.String())
	}

	out := "/opt/cursor/artifacts/d217-proof"
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	d217Replay(t, headSrv.URL, cookie, placeID, payID, out)
	payload := fmt.Sprintf(`{"out":%q,"head":%q,"base":%q,"payPath":%q,"placePath":%q,"owner":{"name":%q,"value":%q}}`,
		out, headSrv.URL, baseSrv.URL, "/owner/deals/"+payID, "/owner/deals/"+placeID, cookie.Name, cookie.Value)
	cmd := exec.Command("node", "/tmp/d217-proof.mjs")
	cmd.Stdin = strings.NewReader(payload)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

func d217BaseAssets(t *testing.T, root string) string {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("git", "archive", "25908e34", "affilio-wp/admin/build")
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

func d217Replay(t *testing.T, origin string, cookie *http.Cookie, placeID, payID, out string) {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var b strings.Builder
	for _, id := range []string{payID, placeID} {
		req, err := http.NewRequest(http.MethodGet, origin+"/owner/api/deals/"+id, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(cookie)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Deal struct {
				Payout map[string]any `json:"payout"`
			} `json:"deal"`
		}
		if err = json.Unmarshal(body, &doc); err != nil {
			t.Fatal(err)
		}
		payout, err := json.Marshal(doc.Deal.Payout)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "GET /owner/api/deals/%s\nCookie: [redacted]\n-> %d\npayout: %s\n\n", id, resp.StatusCode, payout)
		pageReq, err := http.NewRequest(http.MethodGet, origin+"/owner/deals/"+id, nil)
		if err != nil {
			t.Fatal(err)
		}
		pageReq.AddCookie(cookie)
		page, err := client.Do(pageReq)
		if err != nil {
			t.Fatal(err)
		}
		page.Body.Close()
		fmt.Fprintf(&b, "GET /owner/deals/%s\nCookie: [redacted]\n-> %d\n\n", id, page.StatusCode)
	}
	if err := os.WriteFile(filepath.Join(out, "replay.log"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
