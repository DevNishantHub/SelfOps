package fintrack

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/DevNishantHub/SelfOps/Backend/internal/database"
	"github.com/DevNishantHub/SelfOps/Backend/internal/httpx"
	"github.com/DevNishantHub/SelfOps/Backend/internal/users/userstest"
	"github.com/DevNishantHub/SelfOps/Backend/migrations"
)

// twoUsers serves one database to two signed-in people.
func twoUsers(t *testing.T) (a, b http.Handler) {
	t.Helper()
	db := newTestDB(t)
	if err := database.Migrate(context.Background(), db, migrations.Files); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	NewHandler(NewPostgresStore(db)).Register(mux)
	h := httpx.Once(db, mux)
	return userstest.As(h, userstest.Create(t, db, "a@test.dev")), userstest.As(h, userstest.Create(t, db, "b@test.dev"))
}

// Every FinTrack list is private: B sees none of A's records, whatever they are.
func TestUsersNeverSeeEachOthersRecords(t *testing.T) {
	a, b := twoUsers(t)
	cat := mustCreate(t, a, "/fintrack/categories", `{"name":"Food"}`)
	bank := mustCreate(t, a, "/fintrack/accounts", `{"name":"HDFC","kind":"bank","opening_balance_minor":50000}`)
	sav := mustCreate(t, a, "/fintrack/accounts", `{"name":"Reserve","kind":"savings","opening_balance_minor":0}`)
	fund := mustCreate(t, a, "/fintrack/holdings", `{"name":"Index","type":"mutual_fund"}`)
	src := source(t, a, "Client", "earned")
	exp := mustCreate(t, a, "/fintrack/expenses", expense(cat, 1000, "2026-03-05", `"account_id":`+idStr(bank)))
	inc := mustCreate(t, a, "/fintrack/income", `{"kind":"earned","source_id":`+idStr(src)+`,"amount_minor":9000,"received_on":"2026-03-01","account_id":`+idStr(bank)+`}`)
	inv := mustCreate(t, a, "/fintrack/investments", `{"holding_id":`+idStr(fund)+`,"kind":"buy","amount_minor":2000,"txn_on":"2026-03-02","account_id":`+idStr(bank)+`}`)
	save := mustCreate(t, a, "/fintrack/savings", `{"account_id":`+idStr(sav)+`,"from_account_id":`+idStr(bank)+`,"amount_minor":700,"saved_on":"2026-03-03"}`)
	tr := mustCreate(t, a, "/fintrack/transfers", `{"from_account_id":`+idStr(bank)+`,"to_account_id":`+idStr(sav)+`,"amount_minor":300,"transferred_on":"2026-03-04"}`)
	bud := mustCreate(t, a, "/fintrack/budgets", `{"category_id":`+idStr(cat)+`,"amount_minor":5000}`)
	rec := mustCreate(t, a, "/fintrack/recurring", `{"name":"Rent","kind":"expense","amount_minor":20000,"frequency":"monthly","next_due_on":"2026-01-31","active":true,"category_id":`+idStr(cat)+`}`)

	// B's lists: nothing of A's (B only has the default income sources).
	for _, path := range []string{"categories", "accounts", "holdings", "expenses", "income", "investments", "savings", "transfers", "budgets", "recurring"} {
		items, total := list(t, b, "/fintrack/"+path)
		if len(items) != 0 || total != 0 {
			t.Errorf("B sees %d %s of A's: %v", total, path, items)
		}
	}
	srcs, _ := list(t, b, "/fintrack/income-sources?limit=200")
	for _, s := range srcs {
		if s["name"] == "Client" {
			t.Error("B sees A's income source")
		}
	}

	// B cannot read, change or delete A's records by guessing their IDs.
	for path, id := range map[string]int64{"categories": cat, "accounts": bank, "holdings": fund, "expenses": exp, "income": inc,
		"investments": inv, "savings": save, "transfers": tr, "budgets": bud, "recurring": rec, "income-sources": src} {
		url := "/fintrack/" + path + "/" + idStr(id)
		if code, _ := call(t, b, "GET", url, ""); code != 404 {
			t.Errorf("B GET %s = %d, want 404", url, code)
		}
		if code, _ := call(t, b, "DELETE", url, ""); code != 404 {
			t.Errorf("B DELETE %s = %d, want 404", url, code)
		}
	}
	if code, _ := call(t, b, "PUT", "/fintrack/expenses/"+idStr(exp), expense(0, 1, "2026-03-05")); code == 200 {
		t.Error("B edited A's expense")
	}
	if code, _ := call(t, b, "PUT", "/fintrack/categories/"+idStr(cat), `{"name":"Hacked"}`); code != 404 {
		t.Errorf("B renamed A's category: %d", code)
	}
	if code, _ := call(t, b, "POST", "/fintrack/accounts/"+idStr(bank)+"/reconcile", `{"balance_minor":1,"checked_on":"2026-03-05"}`); code != 404 {
		t.Errorf("B reconciled A's account: %d", code)
	}

	// B's dashboard is empty, and A's is untouched.
	_, sum := call(t, b, "GET", "/fintrack/summary?today=2026-03-31", "")
	if sum["expense_gross_minor"] != float64(0) || sum["income_earned_minor"] != float64(0) {
		t.Errorf("B's summary includes A's money: %v", sum)
	}
	if accts, _ := sum["accounts"].([]any); len(accts) != 0 {
		t.Errorf("B's summary lists A's accounts: %v", accts)
	}
	_, sumA := call(t, a, "GET", "/fintrack/summary?today=2026-03-31", "")
	if sumA["expense_gross_minor"] != float64(1000) {
		t.Errorf("A's summary changed: %v", sumA)
	}

	// B running recurring rules must not run A's.
	if _, out := call(t, b, "POST", "/fintrack/recurring/run?today=2026-03-31", ""); out["created"] != float64(0) {
		t.Errorf("B's run created entries: %v", out)
	}
	if _, total := list(t, a, "/fintrack/expenses"); total != 1 {
		t.Errorf("A's expenses changed to %d", total)
	}
}

// A record can only point at the same person's category, account, holding or
// source; the database refuses anything else.
func TestCannotLinkToSomeoneElsesRecords(t *testing.T) {
	a, b := twoUsers(t)
	cat := mustCreate(t, a, "/fintrack/categories", `{"name":"Food"}`)
	bank := mustCreate(t, a, "/fintrack/accounts", `{"name":"HDFC","kind":"bank","opening_balance_minor":0}`)
	sav := mustCreate(t, a, "/fintrack/accounts", `{"name":"Reserve","kind":"savings","opening_balance_minor":0}`)
	fund := mustCreate(t, a, "/fintrack/holdings", `{"name":"Index","type":"mutual_fund"}`)
	src := source(t, a, "Client", "earned")
	mine := mustCreate(t, b, "/fintrack/accounts", `{"name":"Mine","kind":"bank","opening_balance_minor":0}`)

	bad := map[string][2]string{
		"expense in A's category": {"/fintrack/expenses", expense(cat, 100, "2026-03-05")},
		"expense on A's account":  {"/fintrack/expenses", `{"amount_minor":100,"spent_on":"2026-03-05","account_id":` + idStr(bank) + `}`},
		"income from A's source":  {"/fintrack/income", `{"kind":"earned","source_id":` + idStr(src) + `,"amount_minor":1,"received_on":"2026-03-01"}`},
		"buy of A's holding":      {"/fintrack/investments", `{"holding_id":` + idStr(fund) + `,"kind":"buy","amount_minor":1,"txn_on":"2026-03-02"}`},
		"saving into A's account": {"/fintrack/savings", `{"account_id":` + idStr(sav) + `,"amount_minor":1,"saved_on":"2026-03-03"}`},
		"transfer from A's":       {"/fintrack/transfers", `{"from_account_id":` + idStr(bank) + `,"to_account_id":` + idStr(mine) + `,"amount_minor":1,"transferred_on":"2026-03-04"}`},
		"budget on A's category":  {"/fintrack/budgets", `{"category_id":` + idStr(cat) + `,"amount_minor":1}`},
		"rule on A's category":    {"/fintrack/recurring", `{"name":"x","kind":"expense","amount_minor":1,"frequency":"monthly","next_due_on":"2026-01-31","active":true,"category_id":` + idStr(cat) + `}`},
	}
	for name, req := range bad {
		code, out := call(t, b, "POST", req[0], req[1])
		if code != 400 && code != 404 {
			t.Errorf("%s: %d %v, want a refusal", name, code, out)
		}
	}
	// Setting a budget (upsert) on A's category must not overwrite A's budget.
	mustCreate(t, a, "/fintrack/budgets", `{"category_id":`+idStr(cat)+`,"amount_minor":5000}`)
	if code, _ := call(t, b, "PUT", "/fintrack/budgets", `{"category_id":`+idStr(cat)+`,"amount_minor":1}`); code == 200 {
		t.Error("B set a budget on A's category")
	}
	if items, _ := list(t, a, "/fintrack/budgets"); len(items) != 1 || items[0]["amount_minor"] != float64(5000) {
		t.Errorf("A's budget was changed: %v", items)
	}
	// Reassigning A's category is impossible, and moving B's entries into it too.
	mine2 := mustCreate(t, b, "/fintrack/categories", `{"name":"Mine"}`)
	if code, _ := call(t, b, "DELETE", "/fintrack/categories/"+idStr(mine2)+"?reassign_to="+idStr(cat), ""); code == 204 {
		t.Error("B moved entries into A's category")
	}
	if code, _ := call(t, b, "DELETE", "/fintrack/categories/"+idStr(cat)+"?orphan=true", ""); code != 404 {
		t.Errorf("B deleted A's category: %d", code)
	}
	if _, total := list(t, a, "/fintrack/categories"); total != 1 {
		t.Error("A's category is gone")
	}
}

// Two people may use the same names, and idempotency keys never cross over.
func TestNamesAndRequestKeysArePerUser(t *testing.T) {
	a, b := twoUsers(t)
	mustCreate(t, a, "/fintrack/categories", `{"name":"Food"}`)
	mustCreate(t, b, "/fintrack/categories", `{"name":"Food"}`)
	if code, _ := call(t, a, "POST", "/fintrack/categories", `{"name":"food"}`); code != 409 {
		t.Errorf("duplicate within one user = %d, want 409", code)
	}
	post := func(h http.Handler, key string) (int, string) {
		req, _ := http.NewRequest("POST", "/fintrack/categories", strings.NewReader(`{"name":"Travel"}`))
		req.Header.Set("Idempotency-Key", key)
		rec := &recorder{header: http.Header{}}
		h.ServeHTTP(rec, req)
		return rec.code, rec.body.String()
	}
	codeA, bodyA := post(a, "same-key")
	codeB, bodyB := post(b, "same-key")
	if codeA != 201 || codeB != 201 || bodyA == bodyB {
		t.Errorf("same key from two users: %d %d; B must get its own record, not A's replay", codeA, codeB)
	}
}

type recorder struct {
	header http.Header
	code   int
	body   strings.Builder
}

func (r *recorder) Header() http.Header { return r.header }
func (r *recorder) WriteHeader(c int)   { r.code = c }
func (r *recorder) Write(p []byte) (int, error) {
	if r.code == 0 {
		r.code = 200
	}
	return r.body.Write(p)
}
