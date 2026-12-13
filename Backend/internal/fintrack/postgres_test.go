package fintrack

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"github.com/DevNishantHub/SelfOps/Backend/internal/httpx"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/DevNishantHub/SelfOps/Backend/internal/database"
	"github.com/DevNishantHub/SelfOps/Backend/internal/users"
	"github.com/DevNishantHub/SelfOps/Backend/internal/users/userstest"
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
	return userstest.As(httpx.Once(db, mux), userstest.Create(t, db, "owner@test.dev"))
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
	id := int64(out["id"].(float64))
	status, fetched := call(t, h, "GET", path+"/"+idStr(id), "")
	if status != 200 || !reflect.DeepEqual(fetched, out) {
		t.Fatalf("GET %s/%d: %d %v, want %v", path, id, status, fetched, out)
	}
	return id
}

// source returns the id of an income source, creating it unless the migration
// already seeded it (Salary, Freelance, Business, Gift and Other are seeded).
func source(t *testing.T, h http.Handler, name, kind string) int64 {
	t.Helper()
	items, _ := list(t, h, "/fintrack/income-sources?limit=200")
	for _, it := range items {
		if it["name"] == name {
			return int64(it["id"].(float64))
		}
	}
	return mustCreate(t, h, "/fintrack/income-sources", `{"name":"`+name+`","kind":"`+kind+`"}`)
}

func idStr(id int64) string { return strconv.FormatInt(id, 10) }

func expense(cat int64, amount int, date string, extra ...string) string {
	e := `{"category_id":` + idStr(cat) + `,"amount_minor":` + strconv.Itoa(amount) + `,"spent_on":"` + date + `"`
	for _, x := range extra {
		e += "," + x
	}
	return e + "}"
}

// money returns one number from a JSON object.
func money(t *testing.T, m map[string]any, key string) int64 {
	t.Helper()
	v, ok := m[key].(float64)
	if !ok {
		t.Fatalf("%s is %v in %v", key, m[key], m)
	}
	return int64(v)
}

// accountBalance reads one account's computed balance.
func accountBalance(t *testing.T, h http.Handler, id int64) int64 {
	t.Helper()
	items, _ := list(t, h, "/fintrack/accounts?limit=200")
	for _, a := range items {
		if int64(a["id"].(float64)) == id {
			return money(t, a, "balance_minor")
		}
	}
	t.Fatalf("account %d not found", id)
	return 0
}

func TestExpenseCRUDWithCategory(t *testing.T) {
	h := newTestServer(t)
	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food","color":"#15803d"}`)
	rent := mustCreate(t, h, "/fintrack/categories", `{"name":"Rent"}`)

	id := mustCreate(t, h, "/fintrack/expenses", expense(food, 25050, "2026-03-27", `"note":"lunch"`))
	items, total := list(t, h, "/fintrack/expenses")
	if total != 1 || len(items) != 1 {
		t.Fatalf("total %d items %d", total, len(items))
	}
	e := items[0]
	if e["category_name"] != "Food" || e["category_color"] != "#15803d" || e["amount_minor"] != float64(25050) ||
		e["spent_on"] != "2026-03-27" || e["note"] != "lunch" || e["account_id"] != nil {
		t.Fatalf("unexpected expense: %v", e)
	}

	code, out := call(t, h, "PUT", "/fintrack/expenses/"+idStr(id), expense(rent, 999, "2026-03-28"))
	if code != 200 || out["category_name"] != "Rent" || out["amount_minor"] != float64(999) || out["spent_on"] != "2026-03-28" {
		t.Fatalf("replace: %d %v", code, out)
	}
	if code, _ := call(t, h, "PUT", "/fintrack/expenses/9999", expense(rent, 1, "2026-03-28")); code != 404 {
		t.Fatalf("replace missing: %d", code)
	}
	if code, _ := call(t, h, "POST", "/fintrack/expenses", `{"amount_minor":5,"spent_on":"2026-03-28"}`); code != 400 {
		t.Fatalf("an expense needs a category: %d", code)
	}
	if code, _ := call(t, h, "DELETE", "/fintrack/expenses/"+idStr(id), ""); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := call(t, h, "DELETE", "/fintrack/expenses/"+idStr(id), ""); code != 404 {
		t.Fatalf("delete again: %d", code)
	}
}

func TestUnknownReferencesAndDuplicates(t *testing.T) {
	h := newTestServer(t)
	if code, out := call(t, h, "POST", "/fintrack/expenses", expense(404, 100, "2026-03-27")); code != 400 {
		t.Fatalf("unknown category: %d %v", code, out)
	}
	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food"}`)
	if code, out := call(t, h, "POST", "/fintrack/expenses", expense(food, 100, "2026-03-27", `"account_id":404`)); code != 400 {
		t.Fatalf("unknown account: %d %v", code, out)
	}
	if code, _ := call(t, h, "POST", "/fintrack/categories", `{"name":"fOOd"}`); code != 409 {
		t.Fatalf("duplicate category: %d", code)
	}
	mustCreate(t, h, "/fintrack/accounts", `{"name":"HDFC","kind":"bank","opening_balance_minor":100}`)
	if code, _ := call(t, h, "POST", "/fintrack/accounts", `{"name":"hdfc","kind":"cash","opening_balance_minor":0}`); code != 409 {
		t.Fatalf("duplicate account: %d", code)
	}
	if code, _ := call(t, h, "POST", "/fintrack/income-sources", `{"name":" salary ","kind":"earned"}`); code != 409 {
		t.Fatalf("\"Salary\" and \"salary\" must be one source: %d", code)
	}
	mustCreate(t, h, "/fintrack/holdings", `{"name":"Nifty fund","type":"mutual_fund"}`)
	if code, _ := call(t, h, "POST", "/fintrack/holdings", `{"name":"NIFTY FUND","type":"mutual_fund"}`); code != 409 {
		t.Fatalf("duplicate holding: %d", code)
	}
}

// Linking money across tables: every entry with an account moves its balance.
func TestAccountBalancesFollowLinkedEntries(t *testing.T) {
	h := newTestServer(t)
	bank := mustCreate(t, h, "/fintrack/accounts", `{"name":"HDFC","kind":"bank","opening_balance_minor":100000}`)
	cash := mustCreate(t, h, "/fintrack/accounts", `{"name":"Wallet","kind":"cash","opening_balance_minor":0}`)
	vault := mustCreate(t, h, "/fintrack/accounts", `{"name":"RD savings","kind":"savings","opening_balance_minor":50000}`)
	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food"}`)
	salary := source(t, h, "Salary", "earned")
	fund := mustCreate(t, h, "/fintrack/holdings", `{"name":"Nifty fund","type":"mutual_fund"}`)
	b := idStr(bank)

	mustCreate(t, h, "/fintrack/income", `{"kind":"earned","source_id":`+idStr(salary)+`,"amount_minor":200000,"received_on":"2026-03-01","account_id":`+b+`}`)
	mustCreate(t, h, "/fintrack/expenses", expense(food, 30000, "2026-03-02", `"account_id":`+b))
	mustCreate(t, h, "/fintrack/investments", `{"holding_id":`+idStr(fund)+`,"kind":"buy","amount_minor":40000,"txn_on":"2026-03-03","account_id":`+b+`}`)
	mustCreate(t, h, "/fintrack/investments", `{"holding_id":`+idStr(fund)+`,"kind":"sell","amount_minor":10000,"txn_on":"2026-03-04","account_id":`+b+`}`)
	mustCreate(t, h, "/fintrack/savings", `{"account_id":`+idStr(vault)+`,"from_account_id":`+b+`,"amount_minor":25000,"saved_on":"2026-03-05"}`)
	mustCreate(t, h, "/fintrack/transfers", `{"from_account_id":`+b+`,"to_account_id":`+idStr(cash)+`,"amount_minor":5000,"transferred_on":"2026-03-06"}`)
	// An entry with no account changes no balance.
	mustCreate(t, h, "/fintrack/expenses", expense(food, 7777, "2026-03-07"))

	// 100000 + 200000 - 30000 - 40000 + 10000 - 25000 - 5000
	if got := accountBalance(t, h, bank); got != 210000 {
		t.Fatalf("bank balance = %d, want 210000", got)
	}
	if got := accountBalance(t, h, cash); got != 5000 {
		t.Fatalf("wallet balance = %d, want 5000", got)
	}
	if got := accountBalance(t, h, vault); got != 75000 {
		t.Fatalf("savings account balance = %d, want 75000", got)
	}

	// Filtering by account finds entries on either side of a transfer or saving.
	if items, total := list(t, h, "/fintrack/transfers?account_id="+idStr(cash)); total != 1 || items[0]["to_account_name"] != "Wallet" || items[0]["from_account_name"] != "HDFC" {
		t.Fatalf("transfers by account: %v", items)
	}
	if _, total := list(t, h, "/fintrack/savings?account_id="+b); total != 1 {
		t.Fatalf("savings by source account: %d", total)
	}
	if _, total := list(t, h, "/fintrack/expenses?account_id="+b); total != 1 {
		t.Fatalf("expenses by account: %d", total)
	}

	// Editing and deleting an entry moves the balance back.
	items, _ := list(t, h, "/fintrack/transfers")
	tid := int64(items[0]["id"].(float64))
	if code, _ := call(t, h, "DELETE", "/fintrack/transfers/"+idStr(tid), ""); code != 204 {
		t.Fatal("delete transfer")
	}
	if got := accountBalance(t, h, bank); got != 215000 {
		t.Fatalf("after deleting the transfer bank = %d, want 215000", got)
	}
}

func TestLiabilitiesAndOverdraft(t *testing.T) {
	h := newTestServer(t)
	bank := mustCreate(t, h, "/fintrack/accounts", `{"name":"HDFC","kind":"bank","opening_balance_minor":10000}`)
	card := mustCreate(t, h, "/fintrack/accounts", `{"name":"Visa","kind":"credit_card","opening_balance_minor":2000}`)
	loan := mustCreate(t, h, "/fintrack/accounts", `{"name":"Car loan","kind":"loan","opening_balance_minor":0}`)
	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food"}`)

	// A card starts with 2,000 owed (shown as typed) and a balance of -2,000.
	items, _ := list(t, h, "/fintrack/accounts")
	for _, a := range items {
		if a["name"] == "Visa" && (a["liability"] != true || a["opening_balance_minor"] != float64(2000) || a["balance_minor"] != float64(-2000)) {
			t.Fatalf("card: %v", a)
		}
	}
	// Spending on the card raises what is owed.
	mustCreate(t, h, "/fintrack/expenses", expense(food, 3000, "2026-03-01", `"account_id":`+idStr(card)))
	if got := accountBalance(t, h, card); got != -5000 {
		t.Fatalf("card after spending = %d, want -5000", got)
	}
	// Paying the card is a transfer, not an expense.
	mustCreate(t, h, "/fintrack/transfers", `{"from_account_id":`+idStr(bank)+`,"to_account_id":`+idStr(card)+`,"amount_minor":4000,"transferred_on":"2026-03-05"}`)
	if got := accountBalance(t, h, card); got != -1000 {
		t.Fatalf("card after payment = %d, want -1000", got)
	}
	// A loan received is a transfer out of the loan account: it adds money to the bank and debt to the loan.
	mustCreate(t, h, "/fintrack/transfers", `{"from_account_id":`+idStr(loan)+`,"to_account_id":`+idStr(bank)+`,"amount_minor":50000,"transferred_on":"2026-03-06"}`)
	if got := accountBalance(t, h, loan); got != -50000 {
		t.Fatalf("loan = %d, want -50000", got)
	}
	// A bank account may go below zero (overdraft).
	mustCreate(t, h, "/fintrack/expenses", expense(food, 100000, "2026-03-07", `"account_id":`+idStr(bank)))
	if got := accountBalance(t, h, bank); got != 10000-4000+50000-100000 {
		t.Fatalf("overdrawn bank = %d", got)
	}

	// Net worth counts the debts.
	_, out := call(t, h, "GET", "/fintrack/summary?today=2026-03-27", "")
	if money(t, out, "liabilities_minor") != 1000+50000+44000 || money(t, out, "assets_minor") != 0 ||
		money(t, out, "net_worth_minor") != -95000 {
		t.Fatalf("net worth: %v", out)
	}

	// An account that other records depend on cannot be deleted by accident.
	if code, _ := call(t, h, "DELETE", "/fintrack/accounts/"+idStr(card), ""); code != 409 {
		t.Fatalf("deleting an account with transfers: %d", code)
	}
}

func TestReconcileShowsAndFixesDrift(t *testing.T) {
	h := newTestServer(t)
	bank := mustCreate(t, h, "/fintrack/accounts", `{"name":"HDFC","kind":"bank","opening_balance_minor":100000}`)
	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food"}`)
	mustCreate(t, h, "/fintrack/expenses", expense(food, 30000, "2026-03-02", `"account_id":`+idStr(bank)))

	// The books say 70,000; the bank app says 68,500: 1,500 went unrecorded.
	code, out := call(t, h, "POST", "/fintrack/accounts/"+idStr(bank)+"/reconcile", `{"balance_minor":68500,"checked_on":"2026-03-27"}`)
	if code != 200 || money(t, out, "expected_minor") != 70000 || money(t, out, "entered_minor") != 68500 || money(t, out, "drift_minor") != -1500 {
		t.Fatalf("reconcile: %d %v", code, out)
	}
	acc := out["account"].(map[string]any)
	if money(t, acc, "balance_minor") != 68500 || acc["last_checked_on"] != "2026-03-27" || acc["last_drift_minor"] != float64(-1500) {
		t.Fatalf("account after reconcile: %v", acc)
	}
	// Matching again: no drift.
	_, out = call(t, h, "POST", "/fintrack/accounts/"+idStr(bank)+"/reconcile", `{"balance_minor":68500,"checked_on":"2026-03-28"}`)
	if money(t, out, "drift_minor") != 0 {
		t.Fatalf("second check: %v", out)
	}
	if code, _ := call(t, h, "POST", "/fintrack/accounts/9999/reconcile", `{"balance_minor":1,"checked_on":"2026-03-28"}`); code != 404 {
		t.Fatalf("missing account: %d", code)
	}

	// A card is reconciled in amount owed.
	card := mustCreate(t, h, "/fintrack/accounts", `{"name":"Visa","kind":"credit_card","opening_balance_minor":1000}`)
	_, out = call(t, h, "POST", "/fintrack/accounts/"+idStr(card)+"/reconcile", `{"balance_minor":1400,"checked_on":"2026-03-28"}`)
	if money(t, out, "expected_minor") != 1000 || money(t, out, "entered_minor") != 1400 || money(t, out, "drift_minor") != 400 {
		t.Fatalf("card reconcile: %v", out)
	}
	if got := accountBalance(t, h, card); got != -1400 {
		t.Fatalf("card balance = %d", got)
	}
}

func TestSavingsGoIntoSavingsAccounts(t *testing.T) {
	h := newTestServer(t)
	bank := mustCreate(t, h, "/fintrack/accounts", `{"name":"HDFC","kind":"bank","opening_balance_minor":100000}`)
	vault := mustCreate(t, h, "/fintrack/accounts", `{"name":"Emergency","kind":"savings","opening_balance_minor":0}`)

	if code, out := call(t, h, "POST", "/fintrack/savings", `{"account_id":`+idStr(bank)+`,"amount_minor":500,"saved_on":"2026-03-01"}`); code != 400 {
		t.Fatalf("saving into a bank account: %d %v", code, out)
	}
	id := mustCreate(t, h, "/fintrack/savings", `{"account_id":`+idStr(vault)+`,"from_account_id":`+idStr(bank)+`,"amount_minor":5000,"saved_on":"2026-03-01"}`)
	// Saving 5,000 moves it: nothing is typed twice.
	if accountBalance(t, h, bank) != 95000 || accountBalance(t, h, vault) != 5000 {
		t.Fatalf("balances after saving: %d / %d", accountBalance(t, h, bank), accountBalance(t, h, vault))
	}
	if code, _ := call(t, h, "PUT", "/fintrack/savings/"+idStr(id), `{"account_id":`+idStr(vault)+`,"from_account_id":`+idStr(vault)+`,"amount_minor":5000,"saved_on":"2026-03-01"}`); code != 400 {
		t.Fatalf("same account both sides: %d", code)
	}
	items, _ := list(t, h, "/fintrack/savings")
	if items[0]["account_name"] != "Emergency" || items[0]["from_account_name"] != "HDFC" {
		t.Fatalf("saving: %v", items[0])
	}
}

func TestIncomeKindsAndSources(t *testing.T) {
	h := newTestServer(t)
	salary := source(t, h, "Salary", "earned")
	gift := source(t, h, "Gift", "other")
	fund := mustCreate(t, h, "/fintrack/holdings", `{"name":"Nifty fund","type":"mutual_fund"}`)
	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food"}`)

	// A source of the wrong kind is refused.
	if code, _ := call(t, h, "POST", "/fintrack/income", `{"kind":"earned","source_id":`+idStr(gift)+`,"amount_minor":5,"received_on":"2026-03-01"}`); code != 400 {
		t.Fatalf("gift as earned: %d", code)
	}
	mustCreate(t, h, "/fintrack/income", `{"kind":"earned","source_id":`+idStr(salary)+`,"amount_minor":9000000,"received_on":"2026-03-01"}`)
	mustCreate(t, h, "/fintrack/income", `{"kind":"other","source_id":`+idStr(gift)+`,"amount_minor":200000,"received_on":"2026-03-09"}`)
	mustCreate(t, h, "/fintrack/income", `{"kind":"return","holding_id":`+idStr(fund)+`,"amount_minor":1200,"received_on":"2026-03-10"}`)
	mustCreate(t, h, "/fintrack/income", `{"kind":"refund","category_id":`+idStr(food)+`,"amount_minor":300,"received_on":"2026-03-11"}`)

	earned, total := list(t, h, "/fintrack/income?kind=earned")
	if total != 1 || earned[0]["source_name"] != "Salary" {
		t.Fatalf("earned: %v", earned)
	}
	ret, _ := list(t, h, "/fintrack/income?kind=return&holding_id="+idStr(fund))
	if len(ret) != 1 || ret[0]["holding_name"] != "Nifty fund" {
		t.Fatalf("return: %v", ret)
	}
	ref, _ := list(t, h, "/fintrack/income?kind=refund&category_id="+idStr(food))
	if len(ref) != 1 || ref[0]["category_name"] != "Food" {
		t.Fatalf("refund: %v", ref)
	}

	// A source cannot change kind while income uses it.
	if code, _ := call(t, h, "PUT", "/fintrack/income-sources/"+idStr(salary), `{"name":"Salary","kind":"other"}`); code != 400 {
		t.Fatalf("changing kind of a used source: %d", code)
	}
	// Renaming fixes every row at once, because rows point at the source.
	if code, _ := call(t, h, "PUT", "/fintrack/income-sources/"+idStr(salary), `{"name":"Pay","kind":"earned"}`); code != 200 {
		t.Fatalf("rename: %d", code)
	}
	earned, _ = list(t, h, "/fintrack/income?kind=earned")
	if earned[0]["source_name"] != "Pay" {
		t.Fatalf("rename should reach existing income: %v", earned)
	}
}

func TestDeleteWithReassign(t *testing.T) {
	h := newTestServer(t)
	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food"}`)
	dining := mustCreate(t, h, "/fintrack/categories", `{"name":"Dining"}`)
	travel := mustCreate(t, h, "/fintrack/categories", `{"name":"Travel"}`)
	mustCreate(t, h, "/fintrack/expenses", expense(food, 100, "2026-03-01"))
	mustCreate(t, h, "/fintrack/expenses", expense(food, 200, "2026-03-02"))
	mustCreate(t, h, "/fintrack/budgets", `{"category_id":`+idStr(food)+`,"amount_minor":5000}`)
	mustCreate(t, h, "/fintrack/recurring", `{"name":"Swiggy","kind":"expense","amount_minor":1,"frequency":"weekly","next_due_on":"2026-04-01","active":true,"category_id":`+idStr(food)+`}`)

	// In use: refused, nothing silently uncategorized.
	if code, _ := call(t, h, "DELETE", "/fintrack/categories/"+idStr(food), ""); code != 409 {
		t.Fatalf("delete a used category: %d", code)
	}
	if _, total := list(t, h, "/fintrack/categories"); total != 3 {
		t.Fatalf("categories left: %d", total)
	}
	// Unknown target, and moving to itself.
	if code, _ := call(t, h, "DELETE", "/fintrack/categories/"+idStr(food)+"?reassign_to=9999", ""); code != 400 {
		t.Fatalf("unknown target: %d", code)
	}
	if code, _ := call(t, h, "DELETE", "/fintrack/categories/"+idStr(food)+"?reassign_to="+idStr(food), ""); code != 400 {
		t.Fatalf("itself: %d", code)
	}
	// Reassign: expenses, the budget and the rule all move.
	if code, _ := call(t, h, "DELETE", "/fintrack/categories/"+idStr(food)+"?reassign_to="+idStr(dining), ""); code != 204 {
		t.Fatalf("reassign delete: %d", code)
	}
	exps, _ := list(t, h, "/fintrack/expenses?category_id="+idStr(dining))
	if len(exps) != 2 {
		t.Fatalf("expenses should have moved to Dining: %v", exps)
	}
	if b, _ := list(t, h, "/fintrack/budgets"); len(b) != 1 || b[0]["category_name"] != "Dining" {
		t.Fatalf("budget should have moved: %v", b)
	}
	if r, _ := list(t, h, "/fintrack/recurring"); len(r) != 1 || r[0]["category_name"] != "Dining" {
		t.Fatalf("rule should have moved: %v", r)
	}
	// Uncategorize is an explicit choice, and an unused category deletes plainly.
	mustCreate(t, h, "/fintrack/expenses", expense(travel, 50, "2026-03-03"))
	if code, _ := call(t, h, "DELETE", "/fintrack/categories/"+idStr(travel)+"?uncategorize=true", ""); code != 204 {
		t.Fatalf("uncategorize: %d", code)
	}
	exps, _ = list(t, h, "/fintrack/expenses?limit=200")
	var orphans int
	for _, e := range exps {
		if e["category_id"] == nil {
			orphans++
		}
	}
	if orphans != 1 {
		t.Fatalf("one expense should be uncategorized: %v", exps)
	}

	// Income sources: reassign, never orphan.
	a := source(t, h, "Salary", "earned")
	b := source(t, h, "Wages", "earned")
	g := source(t, h, "Gift", "other")
	mustCreate(t, h, "/fintrack/income", `{"kind":"earned","source_id":`+idStr(a)+`,"amount_minor":10,"received_on":"2026-03-01"}`)
	if code, _ := call(t, h, "DELETE", "/fintrack/income-sources/"+idStr(a), ""); code != 409 {
		t.Fatalf("delete used source: %d", code)
	}
	if code, _ := call(t, h, "DELETE", "/fintrack/income-sources/"+idStr(a)+"?reassign_to="+idStr(g), ""); code != 400 {
		t.Fatalf("reassign to the other kind: %d", code)
	}
	if code, _ := call(t, h, "DELETE", "/fintrack/income-sources/"+idStr(a)+"?uncategorize=true", ""); code != 400 {
		t.Fatalf("a source cannot be orphaned: %d", code)
	}
	if code, _ := call(t, h, "DELETE", "/fintrack/income-sources/"+idStr(a)+"?reassign_to="+idStr(b), ""); code != 204 {
		t.Fatalf("reassign source: %d", code)
	}
	if inc, _ := list(t, h, "/fintrack/income"); inc[0]["source_name"] != "Wages" {
		t.Fatalf("income should be on Wages: %v", inc)
	}
}

func TestHoldingsBuysSellsAndGain(t *testing.T) {
	h := newTestServer(t)
	fund := mustCreate(t, h, "/fintrack/holdings", `{"name":"Nifty fund","type":"mutual_fund"}`)
	fd := mustCreate(t, h, "/fintrack/holdings", `{"name":"SBI FD","type":"fixed_deposit","interest_rate_bp":725,"maturity_date":"2027-06-30"}`)
	f := idStr(fund)

	// Three monthly SIP buys, one holding, one current value.
	for _, d := range []string{"2026-01-05", "2026-02-05", "2026-03-05"} {
		mustCreate(t, h, "/fintrack/investments", `{"holding_id":`+f+`,"kind":"buy","amount_minor":10000,"txn_on":"`+d+`"}`)
	}
	mustCreate(t, h, "/fintrack/income", `{"kind":"return","holding_id":`+f+`,"amount_minor":500,"received_on":"2026-03-20"}`)
	mustCreate(t, h, "/fintrack/investments", `{"holding_id":`+f+`,"kind":"sell","amount_minor":5000,"txn_on":"2026-03-25"}`)

	// No current value yet: value = still invested.
	items, _ := list(t, h, "/fintrack/holdings")
	var got map[string]any
	for _, it := range items {
		if it["name"] == "Nifty fund" {
			got = it
		}
	}
	if money(t, got, "bought_minor") != 30000 || money(t, got, "sold_minor") != 5000 || money(t, got, "returns_minor") != 500 ||
		money(t, got, "value_minor") != 25000 || got["current_value_minor"] != nil {
		t.Fatalf("before a value is entered: %v", got)
	}

	// Updating the fund is one edit, whatever the number of buys.
	code, out := call(t, h, "PUT", "/fintrack/holdings/"+f, `{"name":"Nifty fund","type":"mutual_fund","current_value_minor":29000}`)
	if code != 200 || money(t, out, "value_minor") != 29000 || out["value_updated_on"] == nil {
		t.Fatalf("update value: %d %v", code, out)
	}
	// gain = value + sold + returns - bought = 29000 + 5000 + 500 - 30000
	if money(t, out, "gain_minor") != 4500 {
		t.Fatalf("gain = %v", out["gain_minor"])
	}

	// FD details.
	fdItems, _ := list(t, h, "/fintrack/holdings?type=fixed_deposit")
	if len(fdItems) != 1 || fdItems[0]["interest_rate_bp"] != float64(725) || fdItems[0]["maturity_date"] != "2027-06-30" {
		t.Fatalf("FD: %v", fdItems)
	}
	_ = fd

	// Transactions list by holding and kind.
	if sells, total := list(t, h, "/fintrack/investments?holding_id="+f+"&kind=sell"); total != 1 || sells[0]["holding_name"] != "Nifty fund" {
		t.Fatalf("sells: %v", sells)
	}
	if _, total := list(t, h, "/fintrack/investments?holding_id="+f); total != 4 {
		t.Fatalf("all transactions: %d", total)
	}

	// A holding with history cannot be deleted; an empty one can.
	if code, _ := call(t, h, "DELETE", "/fintrack/holdings/"+f, ""); code != 409 {
		t.Fatalf("delete holding with transactions: %d", code)
	}
	if code, _ := call(t, h, "DELETE", "/fintrack/holdings/"+idStr(fd), ""); code != 204 {
		t.Fatalf("delete empty holding: %d", code)
	}
}

func TestRecurringRulesCatchUpOnce(t *testing.T) {
	h := newTestServer(t)
	rent := mustCreate(t, h, "/fintrack/categories", `{"name":"Rent"}`)
	salary := source(t, h, "Salary", "earned")
	fund := mustCreate(t, h, "/fintrack/holdings", `{"name":"Nifty fund","type":"mutual_fund"}`)
	bank := mustCreate(t, h, "/fintrack/accounts", `{"name":"HDFC","kind":"bank","opening_balance_minor":0}`)

	// Rent due on the 31st, since January: Jan 31, Feb 28, Mar 31.
	mustCreate(t, h, "/fintrack/recurring", `{"name":"Rent","kind":"expense","amount_minor":20000,"frequency":"monthly","next_due_on":"2026-01-31","active":true,"category_id":`+idStr(rent)+`,"account_id":`+idStr(bank)+`}`)
	mustCreate(t, h, "/fintrack/recurring", `{"name":"Pay","kind":"income","amount_minor":90000,"frequency":"monthly","next_due_on":"2026-03-01","active":true,"source_id":`+idStr(salary)+`,"account_id":`+idStr(bank)+`}`)
	mustCreate(t, h, "/fintrack/recurring", `{"name":"SIP","kind":"investment","amount_minor":5000,"frequency":"monthly","next_due_on":"2026-03-05","active":true,"holding_id":`+idStr(fund)+`,"account_id":`+idStr(bank)+`}`)
	mustCreate(t, h, "/fintrack/recurring", `{"name":"Paused","kind":"expense","amount_minor":1,"frequency":"weekly","next_due_on":"2026-01-01","active":false,"category_id":`+idStr(rent)+`}`)

	code, out := call(t, h, "POST", "/fintrack/recurring/run?today=2026-03-31", "")
	if code != 200 || out["created"] != float64(3+1+1) {
		t.Fatalf("run: %d %v", code, out)
	}
	exps, total := list(t, h, "/fintrack/expenses")
	if total != 3 || exps[0]["spent_on"] != "2026-03-31" || exps[1]["spent_on"] != "2026-02-28" || exps[2]["spent_on"] != "2026-01-31" || exps[0]["note"] != "Rent" {
		t.Fatalf("rent entries: %v", exps)
	}
	if inc, _ := list(t, h, "/fintrack/income"); len(inc) != 1 || inc[0]["kind"] != "earned" || inc[0]["source_name"] != "Salary" {
		t.Fatalf("salary: %v", inc)
	}
	if buys, _ := list(t, h, "/fintrack/investments?kind=buy"); len(buys) != 1 || buys[0]["holding_name"] != "Nifty fund" {
		t.Fatalf("SIP: %v", buys)
	}
	// 90000 - 3*20000 - 5000: the generated entries are linked to the account.
	if got := accountBalance(t, h, bank); got != 25000 {
		t.Fatalf("bank = %d", got)
	}
	// Running again creates nothing, and the next due date moved on.
	if _, out = call(t, h, "POST", "/fintrack/recurring/run?today=2026-03-31", ""); out["created"] != float64(0) {
		t.Fatalf("second run: %v", out)
	}
	rules, _ := list(t, h, "/fintrack/recurring")
	for _, r := range rules {
		if r["name"] == "Rent" && r["next_due_on"] != "2026-04-30" {
			t.Fatalf("rent next due: %v", r["next_due_on"])
		}
		if r["name"] == "Paused" && r["next_due_on"] != "2026-01-01" {
			t.Fatalf("paused rule must not run: %v", r)
		}
	}
	// Editing an unrelated field while the due date is clamped preserves the anchor.
	for _, r := range rules {
		if r["name"] == "Rent" {
			var in RecurringInput
			data, _ := json.Marshal(r)
			_ = json.Unmarshal(data, &in)
			in.Name = "Monthly rent"
			body, _ := json.Marshal(in)
			if code, _ := call(t, h, "PUT", "/fintrack/recurring/"+idStr(int64(r["id"].(float64))), string(body)); code != 200 {
				t.Fatal(code)
			}
		}
	}
	// Later: April 30 is due again, and the rule goes back to the 31st for May.
	if _, out = call(t, h, "POST", "/fintrack/recurring/run?today=2026-05-31", ""); out["created"] != float64(2+2+2) {
		t.Fatalf("catch-up: %v", out)
	}
	entries, _ := list(t, h, "/fintrack/expenses")
	if entries[0]["spent_on"] != "2026-05-31" {
		t.Fatalf("lost anchor: %v", entries[0])
	}
}

func TestBudgetsAreUniquePerCategory(t *testing.T) {
	h := newTestServer(t)
	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food"}`)
	mustCreate(t, h, "/fintrack/budgets", `{"category_id":`+idStr(food)+`,"amount_minor":500000}`)
	if code, _ := call(t, h, "POST", "/fintrack/budgets", `{"category_id":`+idStr(food)+`,"amount_minor":1}`); code != 409 {
		t.Fatalf("second budget for a category: %d", code)
	}
	if code, _ := call(t, h, "POST", "/fintrack/budgets", `{"category_id":9999,"amount_minor":1}`); code != 400 {
		t.Fatalf("unknown category: %d", code)
	}
}

func TestListFiltersOrderAndPaging(t *testing.T) {
	h := newTestServer(t)
	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food"}`)
	rent := mustCreate(t, h, "/fintrack/categories", `{"name":"Rent"}`)
	mustCreate(t, h, "/fintrack/expenses", expense(food, 100, "2026-03-01"))
	mustCreate(t, h, "/fintrack/expenses", expense(food, 200, "2026-03-15"))
	mustCreate(t, h, "/fintrack/expenses", expense(rent, 5000, "2026-03-15"))
	mustCreate(t, h, "/fintrack/expenses", expense(rent, 300, "2026-04-02"))

	all, total := list(t, h, "/fintrack/expenses")
	if total != 4 || all[0]["spent_on"] != "2026-04-02" || all[3]["spent_on"] != "2026-03-01" {
		t.Fatalf("newest first expected: total %d, %v", total, all)
	}
	if march, total := list(t, h, "/fintrack/expenses?from=2026-03-01&to=2026-03-31"); total != 3 || len(march) != 3 {
		t.Fatalf("march: %d/%d", total, len(march))
	}
	if onlyFrom, total := list(t, h, "/fintrack/expenses?from=2026-03-15"); total != 3 || len(onlyFrom) != 3 {
		t.Fatalf("from only: %d", total)
	}
	if foodOnly, total := list(t, h, "/fintrack/expenses?category_id="+idStr(food)); total != 2 || len(foodOnly) != 2 {
		t.Fatalf("food: %d", total)
	}
	if page, total := list(t, h, "/fintrack/expenses?limit=2&offset=3"); total != 4 || len(page) != 1 || page[0]["spent_on"] != "2026-03-01" {
		t.Fatalf("paging: total %d, %v", total, page)
	}
	if beyond, total := list(t, h, "/fintrack/expenses?limit=2&offset=50"); total != 4 || len(beyond) != 0 {
		t.Fatalf("beyond the end: total %d, %d items", total, len(beyond))
	}
}

func TestSummaryTotals(t *testing.T) {
	h := newTestServer(t)

	// Empty database: all zeros, empty (not null) lists.
	code, out := call(t, h, "GET", "/fintrack/summary?today=2026-03-27", "")
	if code != 200 || out["income_minor"] != float64(0) || out["avg_monthly_expense_minor"] != float64(0) || out["savings_rate_bp"] != nil {
		t.Fatalf("empty summary: %d %v", code, out)
	}
	for _, k := range []string{"expense_by_category", "accounts", "budgets", "trend"} {
		if out[k] == nil {
			t.Fatalf("%s should be [] not null: %v", k, out)
		}
	}
	if len(out["trend"].([]any)) != 6 {
		t.Fatalf("trend should always cover 6 months: %v", out["trend"])
	}

	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food","color":"#15803d"}`)
	rent := mustCreate(t, h, "/fintrack/categories", `{"name":"Rent"}`)
	salary := source(t, h, "Salary", "earned")
	gift := source(t, h, "Gift", "other")
	fund := mustCreate(t, h, "/fintrack/holdings", `{"name":"Fund","type":"mutual_fund","current_value_minor":45000}`)
	gold := mustCreate(t, h, "/fintrack/holdings", `{"name":"Gold","type":"gold"}`)
	hdfc := mustCreate(t, h, "/fintrack/accounts", `{"name":"HDFC","kind":"bank","opening_balance_minor":123400}`)
	vault := mustCreate(t, h, "/fintrack/accounts", `{"name":"Vault","kind":"savings","opening_balance_minor":600}`)
	mustCreate(t, h, "/fintrack/accounts", `{"name":"Visa","kind":"credit_card","opening_balance_minor":10000}`)

	// January and February (completed months), March (the current one).
	mustCreate(t, h, "/fintrack/expenses", expense(food, 30000, "2026-01-10"))
	mustCreate(t, h, "/fintrack/expenses", expense(food, 30000, "2026-02-10"))
	mustCreate(t, h, "/fintrack/expenses", expense(food, 20000, "2026-03-05"))
	mustCreate(t, h, "/fintrack/expenses", expense(food, 10000, "2026-03-20"))
	mustCreate(t, h, "/fintrack/expenses", expense(rent, 50000, "2026-03-01"))
	mustCreate(t, h, "/fintrack/expenses", expense(food, 999999, "2026-09-01")) // future: ignored by the average
	// A refund for food reduces food spending; it is not income.
	mustCreate(t, h, "/fintrack/income", `{"kind":"refund","category_id":`+idStr(food)+`,"amount_minor":5000,"received_on":"2026-03-12"}`)
	mustCreate(t, h, "/fintrack/income", `{"kind":"earned","source_id":`+idStr(salary)+`,"amount_minor":200000,"received_on":"2026-03-01"}`)
	mustCreate(t, h, "/fintrack/income", `{"kind":"other","source_id":`+idStr(gift)+`,"amount_minor":10000,"received_on":"2026-03-10"}`)
	mustCreate(t, h, "/fintrack/income", `{"kind":"return","holding_id":`+idStr(fund)+`,"amount_minor":2000,"received_on":"2026-03-15"}`)
	mustCreate(t, h, "/fintrack/income", `{"kind":"earned","source_id":`+idStr(salary)+`,"amount_minor":200000,"received_on":"2026-02-01"}`)
	mustCreate(t, h, "/fintrack/investments", `{"holding_id":`+idStr(fund)+`,"kind":"buy","amount_minor":40000,"txn_on":"2026-03-03"}`)
	mustCreate(t, h, "/fintrack/investments", `{"holding_id":`+idStr(gold)+`,"kind":"buy","amount_minor":8000,"txn_on":"2026-01-03"}`)
	mustCreate(t, h, "/fintrack/investments", `{"holding_id":`+idStr(gold)+`,"kind":"sell","amount_minor":3000,"txn_on":"2026-03-04"}`)
	mustCreate(t, h, "/fintrack/savings", `{"account_id":`+idStr(vault)+`,"from_account_id":`+idStr(hdfc)+`,"amount_minor":25000,"saved_on":"2026-03-04"}`)
	mustCreate(t, h, "/fintrack/savings", `{"account_id":`+idStr(vault)+`,"amount_minor":7000,"saved_on":"2025-12-04"}`)
	mustCreate(t, h, "/fintrack/budgets", `{"category_id":`+idStr(food)+`,"amount_minor":40000}`)

	// The March period.
	code, out = call(t, h, "GET", "/fintrack/summary?from=2026-03-01&to=2026-03-31&today=2026-03-27", "")
	if code != 200 {
		t.Fatalf("summary: %d %v", code, out)
	}
	want := map[string]float64{
		"income_earned_minor": 200000, "income_other_minor": 10000, "income_return_minor": 2000,
		"income_minor": 212000, "refund_minor": 5000,
		"expense_gross_minor": 80000, "expense_minor": 75000,
		"investment_buy_minor": 40000, "investment_sell_minor": 3000, "investment_minor": 37000,
		"saving_minor":      25000,
		"unallocated_minor": 212000 - 75000 - 37000 - 25000, "from_existing_minor": 0,
		"savings_rate_bp": 6462, // (212000-75000)/212000
		// Holdings, all time: fund 45000 (entered) + gold (8000-3000) 5000.
		"investment_value_minor": 50000, "investment_cost_minor": 45000, "investment_returns_minor": 2000,
		// gain = value + sold + returns - bought = 50000 + 3000 + 2000 - 48000
		"investment_gain_minor": 7000,
		// Balances: HDFC 123400-25000; Vault 600+25000+7000; card owes 10000.
		"assets_minor": 98400 + 32600, "liabilities_minor": 10000, "bank_total_minor": 98400 + 32600 - 10000,
		"net_worth_minor": 98400 + 32600 + 50000 - 10000,
		// Jan and Feb completed: (30000 + 30000)/2. March so far is not averaged in.
		"avg_monthly_expense_minor": 30000, "avg_months": 2,
	}
	for k, v := range want {
		if out[k] != v {
			t.Errorf("%s = %v, want %v", k, out[k], v)
		}
	}
	if out["avg_partial"] != false {
		t.Errorf("avg_partial = %v", out["avg_partial"])
	}
	cats := out["expense_by_category"].([]any)
	if len(cats) != 2 {
		t.Fatalf("categories: %v", cats)
	}
	if first := cats[0].(map[string]any); first["name"] != "Rent" || first["total_minor"] != float64(50000) {
		t.Fatalf("biggest first: %v", cats)
	}
	// Food: 20000 + 10000 - the 5000 refund.
	if second := cats[1].(map[string]any); second["name"] != "Food" || second["total_minor"] != float64(25000) || second["color"] != "#15803d" {
		t.Fatalf("food after refund: %v", cats)
	}
	if accs := out["accounts"].([]any); len(accs) != 3 {
		t.Fatalf("accounts: %v", accs)
	}
	// Budget status is for the current month, after refunds: 25000 of 40000.
	bs := out["budgets"].([]any)
	if b := bs[0].(map[string]any); len(bs) != 1 || b["spent_minor"] != float64(25000) || b["remaining_minor"] != float64(15000) {
		t.Fatalf("budgets: %v", bs)
	}
	// Trend: six months ending March; Jan has spending only, March a savings rate.
	trend := out["trend"].([]any)
	last := trend[5].(map[string]any)
	if last["month"] != "2026-03" || last["income_minor"] != float64(212000) || last["expense_minor"] != float64(75000) || last["savings_rate_bp"] != float64(6462) {
		t.Fatalf("trend March: %v", last)
	}
	if jan := trend[3].(map[string]any); jan["month"] != "2026-01" || jan["expense_minor"] != float64(30000) || jan["savings_rate_bp"] != nil {
		t.Fatalf("trend January: %v", jan)
	}

	// A single day, and all time.
	_, out = call(t, h, "GET", "/fintrack/summary?from=2026-03-20&to=2026-03-20&today=2026-03-27", "")
	if out["expense_minor"] != float64(10000) || out["income_minor"] != float64(0) {
		t.Fatalf("one day: %v", out)
	}
	_, out = call(t, h, "GET", "/fintrack/summary?today=2026-03-27", "")
	if out["income_minor"] != float64(412000) || out["saving_minor"] != float64(32000) {
		t.Fatalf("all time: %v", out)
	}
	if !strings.HasPrefix(out["today"].(string), "2026-03-27") {
		t.Fatalf("today echoed: %v", out["today"])
	}
}

// Early in a month the average must not count the new, mostly empty month.
func TestAverageIgnoresCurrentPartialMonth(t *testing.T) {
	h := newTestServer(t)
	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food"}`)
	mustCreate(t, h, "/fintrack/expenses", expense(food, 30000, "2026-01-10"))
	mustCreate(t, h, "/fintrack/expenses", expense(food, 30000, "2026-02-10"))
	mustCreate(t, h, "/fintrack/expenses", expense(food, 100, "2026-03-02"))
	_, out := call(t, h, "GET", "/fintrack/summary?today=2026-03-02", "")
	if out["avg_monthly_expense_minor"] != float64(30000) || out["avg_months"] != float64(2) || out["avg_partial"] != false {
		t.Fatalf("average on March 2: %v", out)
	}

	// A brand-new user with only this month: the month so far, flagged partial.
	h2 := newTestServer(t)
	c := mustCreate(t, h2, "/fintrack/categories", `{"name":"Food"}`)
	mustCreate(t, h2, "/fintrack/expenses", expense(c, 4200, "2026-03-02"))
	_, out = call(t, h2, "GET", "/fintrack/summary?today=2026-03-02", "")
	if out["avg_monthly_expense_minor"] != float64(4200) || out["avg_months"] != float64(0) || out["avg_partial"] != true {
		t.Fatalf("first month: %v", out)
	}
}

// Spending paid from old money is shown as such, not as "overspent".
func TestFromExistingMoney(t *testing.T) {
	h := newTestServer(t)
	food := mustCreate(t, h, "/fintrack/categories", `{"name":"Food"}`)
	fund := mustCreate(t, h, "/fintrack/holdings", `{"name":"Fund","type":"mutual_fund"}`)
	mustCreate(t, h, "/fintrack/investments", `{"holding_id":`+idStr(fund)+`,"kind":"buy","amount_minor":90000,"txn_on":"2026-01-01"}`)
	mustCreate(t, h, "/fintrack/investments", `{"holding_id":`+idStr(fund)+`,"kind":"sell","amount_minor":40000,"txn_on":"2026-03-02"}`)
	mustCreate(t, h, "/fintrack/expenses", expense(food, 50000, "2026-03-03"))
	_, out := call(t, h, "GET", "/fintrack/summary?from=2026-03-01&to=2026-03-31&today=2026-03-27", "")
	// No income. Out: 50000 spent, -40000 net investing => 10000 came from existing money.
	if out["unallocated_minor"] != float64(-10000) || out["from_existing_minor"] != float64(10000) || out["savings_rate_bp"] != nil {
		t.Fatalf("from existing: %v", out)
	}
}

// The upgrade from the 0004 schema keeps every record and every balance.
func TestUpgradeFromOldSchema(t *testing.T) {
	db := newTestDB(t)
	all := migrations.Files
	old := fstest.MapFS{}
	for _, name := range []string{"0001_habtrack.sql", "0002_task_repetition.sql", "0003_repeat_series.sql", "0004_fintrack.sql"} {
		data, err := all.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: data}
	}
	ctx := context.Background()
	if err := database.Migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO fintrack_categories (name) VALUES ('Food')`,
		`INSERT INTO fintrack_accounts (name, kind, balance_minor) VALUES ('HDFC', 'bank', 100000), ('Cash', 'cash', 2500)`,
		// Spelling variants of one source, a refund-like row and a loan row.
		`INSERT INTO fintrack_income (kind, source, amount_minor, received_on) VALUES
			('earned', 'Salary', 500000, '2026-03-01'), ('earned', 'salary', 500000, '2026-02-01'), ('earned', ' SALARY ', 500000, '2026-01-01'),
			('other', 'Cashback', 300, '2026-03-02'), ('other', 'Gift', 1000, '2026-03-03'), ('other', 'Loan received', 900000, '2026-03-04')`,
		`INSERT INTO fintrack_expenses (category_id, amount_minor, spent_on) VALUES (1, 1000, '2026-03-05'), (NULL, 500, '2026-03-06')`,
		// Three SIP rows for one fund, one with a value; and a stand-alone gold row.
		`INSERT INTO fintrack_investments (name, type, amount_minor, current_value_minor, invested_on) VALUES
			('Nifty fund', 'mutual_fund', 10000, NULL, '2026-01-05'), ('nifty fund', 'mutual_fund', 10000, NULL, '2026-02-05'),
			('Nifty fund', 'mutual_fund', 10000, 31000, '2026-03-05'), ('Gold coin', 'gold', 8000, NULL, '2026-02-01')`,
		// Savings used to sit beside a typed balance: the balance must not change.
		`INSERT INTO fintrack_savings (account_id, amount_minor, saved_on) VALUES (1, 25000, '2026-03-07'), (NULL, 700, '2026-03-08')`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	if err := database.Migrate(ctx, db, all); err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	// The first start after the upgrade hands the old records to the admin.
	admin, err := users.NewPostgresStore(db).EnsureAdmin(ctx, "owner@test.dev")
	if err != nil {
		t.Fatal(err)
	}
	inner := http.NewServeMux()
	NewHandler(NewPostgresStore(db)).Register(inner)
	mux := userstest.As(inner, admin.ID)

	// Balances are exactly what was typed before.
	items, _ := list(t, mux, "/fintrack/accounts")
	for _, a := range items {
		want := map[string]float64{"HDFC": 100000, "Cash": 2500}[a["name"].(string)]
		if a["balance_minor"] != want {
			t.Errorf("%v balance = %v, want %v", a["name"], a["balance_minor"], want)
		}
	}
	// One source per name, however it was spelled.
	srcs, _ := list(t, mux, "/fintrack/income-sources?limit=200")
	salaries := 0
	for _, s := range srcs {
		if strings.EqualFold(strings.TrimSpace(s["name"].(string)), "salary") {
			salaries++
		}
	}
	if salaries != 1 {
		t.Fatalf("expected one Salary source: %v", srcs)
	}
	earned, total := list(t, mux, "/fintrack/income?kind=earned")
	if total != 3 {
		t.Fatalf("earned income kept: %d", total)
	}
	for _, e := range earned {
		if e["source_name"] == nil || !strings.EqualFold(strings.TrimSpace(e["source_name"].(string)), "salary") {
			t.Fatalf("income should point at the one Salary source: %v", e)
		}
	}
	// Cashback became a refund, so it reduces spending instead of inflating income.
	if refunds, _ := list(t, mux, "/fintrack/income?kind=refund"); len(refunds) != 1 {
		t.Fatalf("refund conversion: %v", refunds)
	}
	// Three rows of one fund became one holding with three buys.
	holds, _ := list(t, mux, "/fintrack/holdings")
	if len(holds) != 2 {
		t.Fatalf("holdings: %v", holds)
	}
	for _, hd := range holds {
		if strings.EqualFold(hd["name"].(string), "Nifty fund") {
			// Entered values are summed; an amount with no value counts as its cost: 10000 + 10000 + 31000.
			if hd["bought_minor"] != float64(30000) || hd["value_minor"] != float64(51000) {
				t.Fatalf("Nifty fund: %v", hd)
			}
		}
	}
	if _, total := list(t, mux, "/fintrack/investments?kind=buy"); total != 4 {
		t.Fatalf("buys kept: %d", total)
	}
	// Expenses and savings are all still there; savings keep their account.
	if _, total := list(t, mux, "/fintrack/expenses"); total != 2 {
		t.Fatalf("expenses kept: %d", total)
	}
	if sv, total := list(t, mux, "/fintrack/savings"); total != 2 || len(sv) != 2 {
		t.Fatalf("savings kept: %v", sv)
	}
	// And the summary still works on migrated data.
	if code, _ := call(t, mux, "GET", "/fintrack/summary?today=2026-03-27", ""); code != 200 {
		t.Fatalf("summary after upgrade: %d", code)
	}
}

func TestRetryAndConflictingEdit(t *testing.T) {
	h := newTestServer(t)
	cat := mustCreate(t, h, "/fintrack/categories", `{"name":"Food"}`)
	body := expense(cat, 1234, "2026-12-01")
	create := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/fintrack/expenses", strings.NewReader(body))
		r.Header.Set("Idempotency-Key", "test-expense")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	first := create(body)
	second := create(body)
	if first.Code != 201 || second.Code != 201 || second.Body.String() != first.Body.String() {
		t.Fatalf("receipt: %v %v", first, second)
	}
	if create(expense(cat, 1400, "2026-12-01")).Code != 409 {
		t.Fatal("reused key accepted a different request")
	}
	rows, total := list(t, h, "/fintrack/expenses")
	if total != 1 {
		t.Fatal(total)
	}
	patch, _ := json.Marshal(map[string]any{"original": rows[0], "changes": json.RawMessage(expense(cat, 4500, "2026-12-01"))})
	path := "/fintrack/expenses/" + idStr(int64(rows[0]["id"].(float64)))
	if code, v := call(t, h, "PATCH", path, string(patch)); code != 200 {
		t.Fatal(code, v)
	}
	if code, v := call(t, h, "PATCH", path, string(patch)); code != 409 {
		t.Fatal("stale editor", code, v)
	}
}
