package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestD183ReferenceListsValidate(t *testing.T) {
	root := orpRepoRoot(t)
	const row = "| POST | /orp/validate | Check one envelope. No credential. HTTP 200 `{valid:true}` or HTTP 422 `{errors:[{path,message}]}` for every failing field, schema order, at most 50, with `truncated: true` when more remain. Writes nothing. 30 calls a minute per address, then HTTP 429 |"
	const covers = "/orp/* except /orp/validate and the public GET /orp/spec, /gaps, /schemas, /examples, /mcp, /v1/mcp"
	const bearer = "| Agent bearer | Authorization: Bearer <token> | " + covers + " | POST /orp/join {} returns the token |"
	const oldBearer = "| Agent bearer | Authorization: Bearer <token> | /orp/*, /mcp, /v1/mcp | POST /orp/join {} returns the token |"
	const oldCovers = "/orp/*, /mcp, /v1/mcp"
	for _, rel := range []string{
		filepath.Join("ui", "landing", "public", "reference.md"),
		filepath.Join("affilio-wp", "admin", "build", "landing-v9", "reference.md"),
	} {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if !strings.Contains(text, row) {
			t.Fatalf("%s is missing the validate row", rel)
		}
		if !strings.Contains(text, bearer) || strings.Contains(text, oldBearer) {
			t.Fatalf("%s bearer row still covers /orp/validate", rel)
		}
	}
	for _, rel := range []string{
		filepath.Join("ui", "landing", "src", "reference", "App.tsx"),
		referenceBundleRel(t, root),
	} {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if !strings.Contains(text, covers) || strings.Contains(text, oldCovers) {
			t.Fatalf("%s bearer row still covers /orp/validate", rel)
		}
	}
}

// referenceBundleRel is the hashed script the built /reference page loads.
func referenceBundleRel(t *testing.T, root string) string {
	t.Helper()
	htmlPath := filepath.Join(root, "affilio-wp", "admin", "build", "landing-v9", "reference", "index.html")
	raw, err := os.ReadFile(htmlPath)
	if err != nil {
		t.Fatal(err)
	}
	const marker = `src="/landing-assets/assets/reference-`
	html := string(raw)
	start := strings.Index(html, marker)
	if start < 0 {
		t.Fatal("built reference page has no reference bundle script")
	}
	rest := html[start+len(`src="/landing-assets/`):]
	end := strings.Index(rest, `"`)
	if end < 0 || !strings.HasPrefix(rest, "assets/reference-") || !strings.HasSuffix(rest[:end], ".js") {
		t.Fatal("built reference page script src is not the reference bundle")
	}
	return filepath.Join("affilio-wp", "admin", "build", "landing-v9", rest[:end])
}

func TestD183ValidEnvelope(t *testing.T) {
	t.Run("valid envelope 200, bad envelope 422", func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		r := gin.New()
		(&ORPHost{Entry: &AgentEntry{BaseURL: "http://127.0.0.1:8080"}}).Mount(r)

		good := d183Hello(t)
		rec := postRaw(t, r, "/orp/validate", good, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("valid %d %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"valid":true`) {
			t.Fatalf("valid body %s", rec.Body.String())
		}

		var envelope map[string]any
		if err := json.Unmarshal([]byte(good), &envelope); err != nil {
			t.Fatal(err)
		}
		delete(envelope, "ts")
		bad, err := json.Marshal(envelope)
		if err != nil {
			t.Fatal(err)
		}
		badRec := postRaw(t, r, "/orp/validate", string(bad), nil)
		if badRec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid %d %s", badRec.Code, badRec.Body.String())
		}
		var body struct {
			Errors []orp.FieldError `json:"errors"`
		}
		if err := json.Unmarshal(badRec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Errors) != 1 || body.Errors[0].Path != "/ts" || body.Errors[0].Message != "required" {
			t.Fatalf("errors %#v", body.Errors)
		}

		many, err := os.ReadFile(filepath.Join(orpRepoRoot(t), "docs", "protocol", "schema", "examples", "0.4", "five-party-home-sale.json"))
		if err != nil {
			t.Fatal(err)
		}
		manyRec := postRaw(t, r, "/orp/validate", string(many), nil)
		if manyRec.Code != http.StatusOK {
			t.Fatalf("0.4 %d %s", manyRec.Code, manyRec.Body.String())
		}
	})

	t.Run("three bad fields, stable order", func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		r := gin.New()
		(&ORPHost{Entry: &AgentEntry{BaseURL: "http://127.0.0.1:8080"}}).Mount(r)
		var envelope map[string]any
		if err := json.Unmarshal([]byte(d183Hello(t)), &envelope); err != nil {
			t.Fatal(err)
		}
		delete(envelope, "id")
		delete(envelope, "ts")
		delete(envelope, "from")
		raw, err := json.Marshal(envelope)
		if err != nil {
			t.Fatal(err)
		}
		rec := postRaw(t, r, "/orp/validate", string(raw), nil)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status %d %s", rec.Code, rec.Body.String())
		}
		var body struct {
			Errors    []orp.FieldError `json:"errors"`
			Truncated bool             `json:"truncated"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Truncated {
			t.Fatalf("truncated %s", rec.Body.String())
		}
		want := []orp.FieldError{
			{Path: "/id", Message: "required"},
			{Path: "/ts", Message: "required"},
			{Path: "/from", Message: "required"},
		}
		if len(body.Errors) != len(want) {
			t.Fatalf("errors %s", rec.Body.String())
		}
		for i := range want {
			if body.Errors[i] != want[i] {
				t.Fatalf("error %d got %#v want %#v body %s", i, body.Errors[i], want[i], rec.Body.String())
			}
		}
		again := postRaw(t, r, "/orp/validate", string(raw), nil)
		if again.Body.String() != rec.Body.String() {
			t.Fatalf("order changed\n%s\n%s", rec.Body.String(), again.Body.String())
		}
	})
}

func TestD183ValidateWritesNothing(t *testing.T) {
	t.Run("validate writes nothing", func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		raw := strings.TrimSpace(os.Getenv("AFFILIO_TEST_DATABASE_URL"))
		if raw == "" {
			t.Skip("AFFILIO_TEST_DATABASE_URL not set; skipping DB integration tests")
		}
		dsn, err := withSessionTimeZone(raw, os.Getenv(sessionTimeZoneEnv))
		if err != nil {
			t.Fatal(err)
		}
		var queries atomic.Int32
		cfg, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			t.Fatal(err)
		}
		cfg.ConnConfig.Tracer = d183QueryCounter{n: &queries}
		pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		db := &database.DB{Pool: pool}
		db.ORPBeforeCommit = func(context.Context) error {
			t.Error("validate opened an ORP commit")
			return context.Canceled
		}

		r := gin.New()
		(&ORPHost{Entry: &AgentEntry{DB: db, BaseURL: "http://127.0.0.1:8080"}}).Mount(r)
		rec := postRaw(t, r, "/orp/validate", d183Hello(t), nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("valid %d %s", rec.Code, rec.Body.String())
		}
		bad := postRaw(t, r, "/orp/validate", `{"orp":"0.3"}`, nil)
		if bad.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid %d %s", bad.Code, bad.Body.String())
		}
		if queries.Load() != 0 {
			t.Fatalf("validate ran %d database queries", queries.Load())
		}
	})
}

type d183QueryCounter struct {
	n *atomic.Int32
}

func (c d183QueryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}

func (c d183QueryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func d183Hello(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(orpRepoRoot(t), "docs", "protocol", "schema", "examples", "messages", "01-hello.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
