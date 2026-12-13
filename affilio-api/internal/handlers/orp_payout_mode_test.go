package handlers

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestORPPayoutModeMigration(t *testing.T) {
	db, cleanup := setupTestDBThrough(t, "", "076_orp_test_conversions.sql")
	t.Cleanup(cleanup)
	ctx := context.Background()
	const insert = `INSERT INTO orp_payouts
		(id, deal_id, obligation, payer_owner, payer_party, payee_owner, payee_party, state, amount_minor, currency, rail, basis)
		VALUES ($1, $1, 'pay', '11111111-1111-1111-1111-111111111111', 'orp:example.test/payer',
		'22222222-2222-2222-2222-222222222222', 'orp:example.test/payee', 'held', 100, 'EUR', 'test', 'receipt')`
	if _, err := db.Pool.Exec(ctx, insert, "legacy-example"); err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join("..", "migrations", "077_orp_payout_mode.sql"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := db.Pool.Exec(ctx, string(script)); err != nil {
			t.Fatalf("apply migration %d: %v", i+1, err)
		}
	}
	if _, err := db.Pool.Exec(ctx, insert, "default-example"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"legacy-example", "default-example"} {
		var mode string
		if err := db.Pool.QueryRow(ctx, "SELECT mode FROM orp_payouts WHERE id=$1", id).Scan(&mode); err != nil || mode != "test" {
			t.Errorf("%s mode=%q err=%v", id, mode, err)
		}
	}
	_, err = db.Pool.Exec(ctx, "UPDATE orp_payouts SET mode='invalid' WHERE id='legacy-example'")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Errorf("want check-constraint violation for invalid mode, got %v", err)
	}
}
