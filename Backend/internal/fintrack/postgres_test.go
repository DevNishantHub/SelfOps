package fintrack

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/DevNishantHub/SelfOps/Backend/internal/database"
	"github.com/DevNishantHub/SelfOps/Backend/migrations"
)

// newTestServer starts the full FinTrack API against a real PostgreSQL.
// Set TEST_DATABASE_URL to run these tests; they are skipped otherwise.
// Each test owns a fresh schema.
func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	db := newTestDB(t)
	if err := database.Migrate(context.Background(), db, migrations.Files); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	NewHandler(NewPostgresStore(db)).Register(mux)
	return mux
}

// newTestDB returns a connection to a fresh, empty schema (no tables yet).
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL tests")
	}
	admin, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	var suffix [16]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	schema := "selfops_test_" + hex.EncodeToString(suffix[:])
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { db.Close() })
	return db
}

// send sends one request and returns the status, headers and raw body.
func send(t *testing.T, h http.Handler, method, path, body string) (int, http.Header, []byte) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewBufferString(body)))
	return rec.Code, rec.Header(), rec.Body.Bytes()
}

// call is send for endpoints that return one JSON object.
func call(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	code, _, raw := send(t, h, method, path, body)
	var out map[string]any
	if len(raw) > 0 && raw[0] == '{' {
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("bad JSON %q: %v", raw, err)
		}
	}
	return code, out
}

// list is for endpoints that return a JSON array; it also returns X-Total-Count.
func list(t *testing.T, h http.Handler, path string) ([]map[string]any, int) {
	t.Helper()
	code, hdr, raw := send(t, h, "GET", path, "")
	if code != 200 {
		t.Fatalf("GET %s: %d %s", path, code, raw)
	}
	var out []map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("bad JSON %q: %v", raw, err)
	}
	total, _ := strconv.Atoi(hdr.Get("X-Total-Count"))
	return out, total
}

// mustCreate posts a record and returns its id.
func mustCreate(t *testing.T, h http.Handler, path, body string) int64 {
	t.Helper()
	code, out := call(t, h, "POST", path, body)
	if code != 201 {
		t.Fatalf("POST %s %s: %d %v", path, body, code, out)
	}
	return int64(out["id"].(float64))
}

func expense(cat any, amount int, date string) string {
	c := "null"
	if cat != nil {
		c = strconv.FormatInt(cat.(int64), 10)
	}
	return `{"category_id":` + c + `,"amount_minor":` + strconv.Itoa(amount) + `,"spent_on":"` + date + `"}`
}

func TestExpenseCRUDWithCategory(t *testing.T) {
	h := newTestServer(t)
	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food","color":"#15803d"}`)

	id := mustCreate(t, h, "/fintrack/expenses", `{"category_id":`+strconv.FormatInt(food, 10)+`,"amount_minor":25050,"spent_on":"2026-03-27","note":"lunch"}`)
	items, total := list(t, h, "/fintrack/expenses")
	if total != 1 || len(items) != 1 {
		t.Fatalf("total %d items %d", total, len(items))
	}
	e := items[0]
	if e["category_name"] != "Food" || e["category_color"] != "#15803d" || e["amount_minor"] != float64(25050) ||
		e["spent_on"] != "2026-03-27" || e["note"] != "lunch" {
		t.Fatalf("unexpected expense: %v", e)
	}

	// Replace changes every field and can clear the category.
	code, out := call(t, h, "PUT", "/fintrack/expenses/"+strconv.FormatInt(id, 10), expense(nil, 999, "2026-03-28"))
	if code != 200 || out["category_id"] != nil || out["category_name"] != nil || out["amount_minor"] != float64(999) || out["spent_on"] != "2026-03-28" {
		t.Fatalf("replace: %d %v", code, out)
	}
	if code, _ := call(t, h, "PUT", "/fintrack/expenses/9999", expense(nil, 1, "2026-03-28")); code != 404 {
		t.Fatalf("replace missing: %d", code)
	}
	if code, _ := call(t, h, "DELETE", "/fintrack/expenses/"+strconv.FormatInt(id, 10), ""); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := call(t, h, "DELETE", "/fintrack/expenses/"+strconv.FormatInt(id, 10), ""); code != 404 {
		t.Fatalf("delete again: %d", code)
	}
}

func TestUnknownReferencesAndDuplicates(t *testing.T) {
	h := newTestServer(t)
	if code, out := call(t, h, "POST", "/fintrack/expenses", expense(int64(404), 100, "2026-03-27")); code != 400 {
		t.Fatalf("unknown category: %d %v", code, out)
	}
	if code, out := call(t, h, "POST", "/fintrack/savings", `{"account_id":404,"amount_minor":100,"saved_on":"2026-03-27"}`); code != 400 {
		t.Fatalf("unknown account: %d %v", code, out)
	}
	mustCreate(t, h, "/fintrack/categories", `{"name":"Food"}`)
	if code, _ := call(t, h, "POST", "/fintrack/categories", `{"name":"fOOd"}`); code != 409 {
		t.Fatalf("duplicate category: %d", code)
	}
	mustCreate(t, h, "/fintrack/accounts", `{"name":"HDFC","kind":"bank","balance_minor":100}`)
	if code, _ := call(t, h, "POST", "/fintrack/accounts", `{"name":"hdfc","kind":"cash","balance_minor":0}`); code != 409 {
		t.Fatalf("duplicate account: %d", code)
	}
}

func TestDeletingCategoryOrAccountKeepsRecords(t *testing.T) {
	h := newTestServer(t)
	cat := mustCreate(t, h, "/fintrack/categories", `{"name":"Travel"}`)
	acc := mustCreate(t, h, "/fintrack/accounts", `{"name":"SBI","kind":"bank","balance_minor":5000}`)
	mustCreate(t, h, "/fintrack/expenses", expense(cat, 700, "2026-03-27"))
	mustCreate(t, h, "/fintrack/savings", `{"account_id":`+strconv.FormatInt(acc, 10)+`,"amount_minor":300,"saved_on":"2026-03-27"}`)

	if code, _ := call(t, h, "DELETE", "/fintrack/categories/"+strconv.FormatInt(cat, 10), ""); code != 204 {
		t.Fatal("delete category")
	}
	if code, _ := call(t, h, "DELETE", "/fintrack/accounts/"+strconv.FormatInt(acc, 10), ""); code != 204 {
		t.Fatal("delete account")
	}
	exps, _ := list(t, h, "/fintrack/expenses")
	if len(exps) != 1 || exps[0]["category_id"] != nil || exps[0]["category_name"] != nil {
		t.Fatalf("expense should stay, uncategorized: %v", exps)
	}
	sav, _ := list(t, h, "/fintrack/savings")
	if len(sav) != 1 || sav[0]["account_id"] != nil || sav[0]["account_name"] != nil {
		t.Fatalf("saving should stay, without account: %v", sav)
	}
}

func TestListFiltersOrderAndPaging(t *testing.T) {
	h := newTestServer(t)
	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food"}`)
	rent := mustCreate(t, h, "/fintrack/categories", `{"name":"Rent"}`)
	mustCreate(t, h, "/fintrack/expenses", expense(food, 100, "2026-03-01"))
	mustCreate(t, h, "/fintrack/expenses", expense(food, 200, "2026-03-15"))
	mustCreate(t, h, "/fintrack/expenses", expense(rent, 5000, "2026-03-15"))
	mustCreate(t, h, "/fintrack/expenses", expense(nil, 300, "2026-04-02"))

	all, total := list(t, h, "/fintrack/expenses")
	if total != 4 || all[0]["spent_on"] != "2026-04-02" || all[3]["spent_on"] != "2026-03-01" {
		t.Fatalf("newest first expected: total %d, %v", total, all)
	}

	march, total := list(t, h, "/fintrack/expenses?from=2026-03-01&to=2026-03-31")
	if total != 3 || len(march) != 3 {
		t.Fatalf("march: %d/%d", total, len(march))
	}
	onlyFrom, total := list(t, h, "/fintrack/expenses?from=2026-03-15")
	if total != 3 || len(onlyFrom) != 3 {
		t.Fatalf("from only: %d", total)
	}
	foodOnly, total := list(t, h, "/fintrack/expenses?category_id="+strconv.FormatInt(food, 10))
	if total != 2 || len(foodOnly) != 2 {
		t.Fatalf("food: %d", total)
	}
	page, total := list(t, h, "/fintrack/expenses?limit=2&offset=3")
	if total != 4 || len(page) != 1 || page[0]["spent_on"] != "2026-03-01" {
		t.Fatalf("paging: total %d, %v", total, page)
	}
	beyond, total := list(t, h, "/fintrack/expenses?limit=2&offset=50")
	if total != 4 || len(beyond) != 0 {
		t.Fatalf("beyond the end: total %d, %d items", total, len(beyond))
	}
}

func TestIncomeInvestmentAndSavingLists(t *testing.T) {
	h := newTestServer(t)
	mustCreate(t, h, "/fintrack/income", `{"kind":"earned","source":"Salary","amount_minor":9000000,"received_on":"2026-03-01"}`)
	mustCreate(t, h, "/fintrack/income", `{"kind":"other","source":"Birthday gift","amount_minor":200000,"received_on":"2026-03-09"}`)
	earned, total := list(t, h, "/fintrack/income?kind=earned")
	if total != 1 || earned[0]["source"] != "Salary" {
		t.Fatalf("earned: %v", earned)
	}
	other, _ := list(t, h, "/fintrack/income?kind=other")
	if len(other) != 1 || other[0]["source"] != "Birthday gift" {
		t.Fatalf("other: %v", other)
	}

	mustCreate(t, h, "/fintrack/investments", `{"name":"Nifty 50 fund","type":"mutual_fund","amount_minor":500000,"current_value_minor":530000,"invested_on":"2026-03-05"}`)
	mustCreate(t, h, "/fintrack/investments", `{"name":"Gold coin","type":"gold","amount_minor":100000,"invested_on":"2026-02-05"}`)
	gold, total := list(t, h, "/fintrack/investments?type=gold")
	if total != 1 || gold[0]["current_value_minor"] != nil {
		t.Fatalf("gold: %v", gold)
	}

	acc := mustCreate(t, h, "/fintrack/accounts", `{"name":"HDFC","kind":"bank","balance_minor":0}`)
	mustCreate(t, h, "/fintrack/savings", `{"account_id":`+strconv.FormatInt(acc, 10)+`,"amount_minor":1000,"saved_on":"2026-03-01"}`)
	mustCreate(t, h, "/fintrack/savings", `{"amount_minor":2000,"saved_on":"2026-03-02"}`)
	byAcc, total := list(t, h, "/fintrack/savings?account_id="+strconv.FormatInt(acc, 10))
	if total != 1 || byAcc[0]["account_name"] != "HDFC" {
		t.Fatalf("savings by account: %v", byAcc)
	}
}

func TestAccountBalanceUpdate(t *testing.T) {
	h := newTestServer(t)
	id := mustCreate(t, h, "/fintrack/accounts", `{"name":"HDFC","kind":"bank","balance_minor":150000}`)
	code, out := call(t, h, "PUT", "/fintrack/accounts/"+strconv.FormatInt(id, 10), `{"name":"HDFC Savings","kind":"bank","balance_minor":175050}`)
	if code != 200 || out["balance_minor"] != float64(175050) || out["name"] != "HDFC Savings" {
		t.Fatalf("update: %d %v", code, out)
	}
	if code, _ := call(t, h, "POST", "/fintrack/accounts", `{"name":"Wallet","kind":"wallet","balance_minor":-1}`); code != 400 {
		t.Fatalf("negative balance: %d", code)
	}
}

func TestSummaryTotals(t *testing.T) {
	h := newTestServer(t)

	// Empty database: all zeros, empty (not null) lists.
	code, out := call(t, h, "GET", "/fintrack/summary?today=2026-03-27", "")
	if code != 200 || out["income_minor"] != float64(0) || out["avg_monthly_expense_minor"] != float64(0) {
		t.Fatalf("empty summary: %d %v", code, out)
	}
	if out["expense_by_category"] == nil || out["accounts"] == nil {
		t.Fatalf("lists should be [] not null: %v", out)
	}

	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food","color":"#15803d"}`)
	rent := mustCreate(t, h, "/fintrack/categories", `{"name":"Rent"}`)
	// March (the period) and an earlier month.
	mustCreate(t, h, "/fintrack/expenses", expense(food, 20000, "2026-03-05"))
	mustCreate(t, h, "/fintrack/expenses", expense(food, 10000, "2026-03-20"))
	mustCreate(t, h, "/fintrack/expenses", expense(rent, 50000, "2026-03-01"))
	mustCreate(t, h, "/fintrack/expenses", expense(nil, 5000, "2026-03-27"))
	mustCreate(t, h, "/fintrack/expenses", expense(food, 30000, "2026-01-10"))
	mustCreate(t, h, "/fintrack/expenses", expense(food, 999999, "2026-09-01")) // future: ignored by the average

	mustCreate(t, h, "/fintrack/income", `{"kind":"earned","source":"Salary","amount_minor":200000,"received_on":"2026-03-01"}`)
	mustCreate(t, h, "/fintrack/income", `{"kind":"other","source":"Gift","amount_minor":10000,"received_on":"2026-03-10"}`)
	mustCreate(t, h, "/fintrack/income", `{"kind":"earned","source":"Salary","amount_minor":200000,"received_on":"2026-02-01"}`)
	mustCreate(t, h, "/fintrack/investments", `{"name":"Fund","type":"mutual_fund","amount_minor":40000,"current_value_minor":45000,"invested_on":"2026-03-03"}`)
	mustCreate(t, h, "/fintrack/investments", `{"name":"Gold","type":"gold","amount_minor":8000,"invested_on":"2026-01-03"}`)
	acc := mustCreate(t, h, "/fintrack/accounts", `{"name":"HDFC","kind":"bank","balance_minor":123400}`)
	mustCreate(t, h, "/fintrack/accounts", `{"name":"Cash","kind":"cash","balance_minor":600}`)
	mustCreate(t, h, "/fintrack/savings", `{"account_id":`+strconv.FormatInt(acc, 10)+`,"amount_minor":25000,"saved_on":"2026-03-04"}`)
	mustCreate(t, h, "/fintrack/savings", `{"amount_minor":7000,"saved_on":"2025-12-04"}`)

	// The March period.
	code, out = call(t, h, "GET", "/fintrack/summary?from=2026-03-01&to=2026-03-31&today=2026-03-27", "")
	if code != 200 {
		t.Fatalf("summary: %d %v", code, out)
	}
	want := map[string]float64{
		"income_earned_minor": 200000, "income_other_minor": 10000, "income_minor": 210000,
		"expense_minor": 85000, "investment_minor": 40000, "saving_minor": 25000,
		"unallocated_minor":      210000 - 85000 - 40000 - 25000,
		"investment_value_minor": 45000 + 8000,
		"bank_total_minor":       124000,
		// Jan..Mar are 3 months since the first expense: (20000+10000+50000+5000+30000)/3.
		"avg_monthly_expense_minor": 38333,
	}
	for k, v := range want {
		if out[k] != v {
			t.Errorf("%s = %v, want %v", k, out[k], v)
		}
	}
	cats := out["expense_by_category"].([]any)
	if len(cats) != 3 {
		t.Fatalf("categories: %v", cats)
	}
	first := cats[0].(map[string]any)
	if first["name"] != "Rent" || first["total_minor"] != float64(50000) {
		t.Fatalf("biggest first: %v", cats)
	}
	second := cats[1].(map[string]any)
	if second["name"] != "Food" || second["total_minor"] != float64(30000) || second["color"] != "#15803d" {
		t.Fatalf("food: %v", cats)
	}
	third := cats[2].(map[string]any)
	if third["name"] != "Uncategorized" || third["category_id"] != nil || third["total_minor"] != float64(5000) {
		t.Fatalf("uncategorized: %v", cats)
	}
	if accs := out["accounts"].([]any); len(accs) != 2 {
		t.Fatalf("accounts: %v", accs)
	}

	// A single day, and all time.
	_, out = call(t, h, "GET", "/fintrack/summary?from=2026-03-27&to=2026-03-27&today=2026-03-27", "")
	if out["expense_minor"] != float64(5000) || out["income_minor"] != float64(0) {
		t.Fatalf("one day: %v", out)
	}
	_, out = call(t, h, "GET", "/fintrack/summary?today=2026-03-27", "")
	if out["income_minor"] != float64(410000) || out["saving_minor"] != float64(32000) || out["expense_minor"] != float64(85000+30000+999999) {
		t.Fatalf("all time: %v", out)
	}
	if !strings.HasPrefix(out["today"].(string), "2026-03-27") {
		t.Fatalf("today echoed: %v", out["today"])
	}
}
