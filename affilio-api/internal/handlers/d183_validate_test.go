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
