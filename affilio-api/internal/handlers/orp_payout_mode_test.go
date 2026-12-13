package handlers

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestORPPayoutWritersOnlyWriteTestMode(t *testing.T) {
	const table = `(?:public\s*\.\s*)?"?orp_payouts"?`
	writes := regexp.MustCompile(`(?i)\b(?:insert\s+into|update\s+(?:only\s+)?)\s*` + table + `(?:\s|\(|$)`)
	insert := regexp.MustCompile(`(?is)^insert\s+into\s+` + table + `\s*\(([^)]+)\)\s*(select|values)\b`)
	update := regexp.MustCompile(`(?is)^(?:update\s+(?:only\s+)?` + table + `\s+[^;]*?|do\s+update\s+)\bset\s+`)
	doUpdate := regexp.MustCompile(`(?i)\bdo\s+update\s+set\s+`)
	mode := regexp.MustCompile(`(?i)\bmode\b`)
	files := token.NewFileSet()
	inserts := 0
	root := filepath.Join("..", "..")
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(node ast.Node) bool {
			lit, ok := node.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			sql, _ := strconv.Unquote(lit.Value)
			for _, match := range writes.FindAllStringIndex(sql, -1) {
				stmt := sql[match[0]:]
				at := files.Position(lit.Pos()).String()
				checkUpdate := func(stmt string) {
					header := update.FindStringIndex(stmt)
					if header == nil {
						t.Errorf("%s: cannot audit ORP payout UPDATE", at)
						return
					}
					sets, _ := splitPayoutSQLList(stmt[header[1]:])
					for _, set := range sets {
						lhs, rhs, _ := strings.Cut(set, "=")
						if mode.MatchString(lhs) && (!strings.EqualFold(strings.Trim(strings.TrimSpace(lhs), `"`), "mode") || strings.TrimSpace(rhs) != "'test'") {
							t.Errorf("%s: ORP payout UPDATE must preserve mode or explicitly set mode = 'test'", at)
						}
					}
				}
				if strings.EqualFold(stmt[:6], "update") {
					checkUpdate(stmt)
					continue
				}
				inserts++
				header := insert.FindStringSubmatchIndex(stmt)
				if header == nil {
					t.Errorf("%s: cannot audit ORP payout INSERT", at)
					continue
				}
				modeIndex := -1
				for i, col := range strings.Split(stmt[header[2]:header[3]], ",") {
					if strings.EqualFold(strings.Trim(strings.TrimSpace(col), `"`), "mode") {
						modeIndex = i
					}
				}
				values := strings.TrimSpace(stmt[header[1]:])
				checkValues := func(list []string) {
					if modeIndex < 0 || modeIndex >= len(list) || list[modeIndex] != "'test'" {
						t.Errorf("%s: ORP payout INSERT must explicitly set mode to 'test'", at)
					}
				}
				if strings.EqualFold(stmt[header[4]:header[5]], "values") {
					for {
						if !strings.HasPrefix(values, "(") {
							t.Errorf("%s: cannot audit ORP payout VALUES", at)
							break
						}
						list, rest := splitPayoutSQLList(values[1:])
						checkValues(list)
						values = strings.TrimSpace(rest)
						if !strings.HasPrefix(values, ",") {
							break
						}
						values = strings.TrimSpace(values[1:])
					}
				} else {
					list, _ := splitPayoutSQLList(values)
					checkValues(list)
				}
				if conflict := doUpdate.FindStringIndex(stmt); conflict != nil {
					checkUpdate(stmt[conflict[0]:])
				}
			}
			return true
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if inserts == 0 {
		t.Fatal("no ORP payout INSERT statements found")
	}
}

var payoutSQLListToken = regexp.MustCompile(`(?i)'(?:''|[^'])*'|"(?:""|[^"])*"|[(),;]|\b(?:from|where|returning|on\s+conflict)\b`)

func splitPayoutSQLList(sql string) ([]string, string) {
	var list []string
	start, depth := 0, 0
	for _, loc := range payoutSQLListToken.FindAllStringIndex(sql, -1) {
		switch sql[loc[0]:loc[1]] {
		case "(":
			depth++
			continue
		case ")":
			depth--
			if depth >= 0 {
				continue
			}
		}
		if depth > 0 || sql[loc[0]] == '\'' || sql[loc[0]] == '"' {
			continue
		}
		list = append(list, strings.TrimSpace(sql[start:loc[0]]))
		if sql[loc[0]] != ',' {
			return list, sql[loc[1]:]
		}
		start = loc[1]
	}
	return append(list, strings.TrimSpace(sql[start:])), ""
}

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
