package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/DevNishantHub/SelfOps/Backend/internal/database"
	"github.com/DevNishantHub/SelfOps/Backend/internal/fintrack"
	"github.com/DevNishantHub/SelfOps/Backend/internal/users/userstest"
	"github.com/DevNishantHub/SelfOps/Backend/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Exercise every money tool in a private schema, including balance changes
// across both ends of a transfer and repeated budgets for one category.
func TestFinanceToolsWithPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("selfops_chat_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	if err := database.Migrate(ctx, db, migrations.Files); err != nil {
		t.Fatal(err)
	}
	ctx = userstest.Ctx(userstest.Create(t, db, "owner@test.dev"))
	box := toolbox{finance: fintrack.NewPostgresStore(db), now: func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }, loc: time.UTC}
	call := func(tool, payload string) map[string]any {
		t.Helper()
		var args map[string]any
		if err := json.Unmarshal([]byte(payload), &args); err != nil {
			t.Fatal(err)
		}
		box.writes = 0 // each call stands in for a separate chat message
		result, _ := box.call(ctx, tool, args)
		if result["error"] != nil {
			t.Fatalf("%s: %v", tool, result)
		}
		return result
	}
	call("add_account", `{"name":"HDFC","kind":"bank","opening_balance":500}`)
	call("add_account", `{"name":"Reserve","kind":"savings"}`)
	call("add_expense_category", `{"name":"Food"}`)
	call("add_income_source", `{"name":"Client","kind":"earned"}`)
	call("add_holding", `{"name":"Index","type":"mutual_fund"}`)
	call("add_expense", `{"amount":12.34,"account":"hdfc","category":"Food"}`)
	call("add_income", `{"amount":50,"kind":"earned","source":"Client","account":"HDFC"}`)
	call("add_income", `{"amount":10,"kind":"other","source":"Gift","account":"HDFC"}`)
	call("add_income", `{"amount":1,"kind":"return","holding":"Index","account":"HDFC"}`)
	call("add_income", `{"amount":2,"kind":"refund","category":"Food","account":"HDFC"}`)
	call("add_investment", `{"amount":100,"kind":"buy","holding":"Index","account":"HDFC"}`)
	call("add_investment", `{"amount":20,"kind":"sell","holding":"Index","account":"HDFC"}`)
	call("add_saving", `{"amount":25,"from_account":"HDFC","account":"Reserve"}`)
	out := call("add_transfer", `{"amount":15,"from_account":"Reserve","to_account":"HDFC"}`)
	balances := map[string]int64{}
	for _, a := range out["balances"].([]fintrack.Account) {
		balances[a.Name] = a.BalanceMinor
	}
	if balances["Reserve"] != 1000 || balances["HDFC"] != 46066 {
		t.Fatalf("balances: %v", balances)
	}
	call("add_recurring", `{"name":"Lunch","kind":"expense","category":"Food","amount":25,"frequency":"weekly","next_due_on":"2026-12-08"}`)
	first := call("set_budget", `{"category":"Food","amount":100}`)["record"].(fintrack.Budget)
	second := call("set_budget", `{"category":"Food","amount":200}`)["record"].(fintrack.Budget)
	if first.ID != second.ID || second.AmountMinor != 20000 {
		t.Fatalf("budget upsert: %+v", second)
	}
	for _, c := range collections {
		r := call("list_records", fmt.Sprintf(`{"collection":%q}`, c.name))
		if r["total"].(int) < 1 {
			t.Errorf("empty %s", c.name)
		}
	}
	// From chat, reconciling only previews: nothing is saved until the user confirms.
	r := call("reconcile_account", `{"account":"HDFC","balance":400}`)
	if r["status"] != "not_saved" || r["entered_minor"] != int64(40000) {
		t.Fatalf("reconcile preview: %v", r)
	}
	before := r["account"].(fintrack.Account).BalanceMinor
	if before == 40000 {
		t.Fatal("preview changed the balance")
	}
	// The Confirm button calls the real endpoint, which is what changes the books.
	rec, err := box.finance.Reconcile(ctx, r["account"].(fintrack.Account).ID, fintrack.ReconcileInput{BalanceMinor: 40000, CheckedOn: "2026-12-08"})
	if err != nil || rec.Account.BalanceMinor != 40000 {
		t.Fatalf("confirmed reconcile: %+v %v", rec, err)
	}
	call("add_expense_category", `{"name":"Travel"}`)
	call("set_budget", `{"category":"Travel","amount":10}`)
	if rows := call("list_records", `{"collection":"budgets","category":"Food"}`); rows["total"] != 1 {
		t.Fatalf("filtered budgets: %v", rows)
	}
	if rows := call("list_records", `{"collection":"income","kind":"return","account":"HDFC"}`); rows["total"] != 1 {
		t.Fatalf("filtered income: %v", rows)
	}
	if result, _ := box.call(ctx, "list_records", map[string]any{"collection": "accounts", "from": "2026-01-01"}); result["error"] == nil {
		t.Fatal("unsupported filter accepted")
	}
	// Asking for a summary is read-only: it must not apply recurring rules.
	call("finance_summary", "{}")
	call("finance_summary", "{}")
	if rows := call("list_records", `{"collection":"expenses"}`); rows["total"] != 1 {
		t.Fatalf("finance_summary changed the ledger: %v", rows)
	}
	// The dashboard applies due rules (once only, however often it runs).
	for range 2 {
		if _, err := box.finance.RunRecurring(ctx, "2026-12-08"); err != nil {
			t.Fatal(err)
		}
	}
	if rows := call("list_records", `{"collection":"expenses"}`); rows["total"] != 2 {
		t.Fatalf("recurrence catch-up: %v", rows)
	}

}
