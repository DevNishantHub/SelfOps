package fintrack

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"
)

// memRepo is an in-memory Repo, so handler behaviour can be tested without
// PostgreSQL. build turns an input into a stored record; check can reject an
// input the way the database would (duplicate name, unknown reference).
type memRepo[In, Out any] struct {
	items   map[int64]Out
	next    int64
	build   func(id int64, in In) Out
	check   func(in In) error
	failAll error // when set, every call returns it
	lastF   ListFilter
}

func newMemRepo[In, Out any](build func(int64, In) Out) *memRepo[In, Out] {
	return &memRepo[In, Out]{items: map[int64]Out{}, next: 1, build: build}
}

func (m *memRepo[In, Out]) List(_ context.Context, f ListFilter) ([]Out, int, error) {
	m.lastF = f
	if m.failAll != nil {
		return nil, 0, m.failAll
	}
	ids := make([]int64, 0, len(m.items))
	for id := range m.items {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var out []Out
	for _, id := range ids {
		out = append(out, m.items[id])
	}
	return out, len(out) + 40, nil // pretend more rows exist than this page holds
}

func (m *memRepo[In, Out]) Create(_ context.Context, in In) (Out, error) {
	var zero Out
	if m.failAll != nil {
		return zero, m.failAll
	}
	if m.check != nil {
		if err := m.check(in); err != nil {
			return zero, err
		}
	}
	v := m.build(m.next, in)
	m.items[m.next] = v
	m.next++
	return v, nil
}

func (m *memRepo[In, Out]) Replace(_ context.Context, id int64, in In) (Out, error) {
	var zero Out
	if m.failAll != nil {
		return zero, m.failAll
	}
	if _, ok := m.items[id]; !ok {
		return zero, ErrNotFound
	}
	if m.check != nil {
		if err := m.check(in); err != nil {
			return zero, err
		}
	}
	m.items[id] = m.build(id, in)
	return m.items[id], nil
}

func (m *memRepo[In, Out]) Delete(_ context.Context, id int64) error {
	if m.failAll != nil {
		return m.failAll
	}
	if _, ok := m.items[id]; !ok {
		return ErrNotFound
	}
	delete(m.items, id)
	return nil
}

type fakeStore struct {
	categories  *memRepo[CategoryInput, Category]
	accounts    *memRepo[AccountInput, Account]
	income      *memRepo[IncomeInput, Income]
	expenses    *memRepo[ExpenseInput, Expense]
	investments *memRepo[InvestmentInput, Investment]
	savings     *memRepo[SavingInput, Saving]

	summary     Summary
	summaryErr  error
	summaryQ    SummaryQuery
	summaryRuns int
}

func (f *fakeStore) Categories() Repo[CategoryInput, Category]      { return f.categories }
func (f *fakeStore) Accounts() Repo[AccountInput, Account]          { return f.accounts }
func (f *fakeStore) Income() Repo[IncomeInput, Income]              { return f.income }
func (f *fakeStore) Expenses() Repo[ExpenseInput, Expense]          { return f.expenses }
func (f *fakeStore) Investments() Repo[InvestmentInput, Investment] { return f.investments }
func (f *fakeStore) Savings() Repo[SavingInput, Saving]             { return f.savings }
func (f *fakeStore) Summary(_ context.Context, q SummaryQuery) (Summary, error) {
	f.summaryQ = q
	f.summaryRuns++
	return f.summary, f.summaryErr
}

func newFakeStore() *fakeStore {
	f := &fakeStore{
		categories: newMemRepo(func(id int64, in CategoryInput) Category {
			return Category{ID: id, Name: in.Name, Color: in.Color}
		}),
		accounts: newMemRepo(func(id int64, in AccountInput) Account {
			return Account{ID: id, Name: in.Name, Kind: in.Kind, BalanceMinor: in.BalanceMinor}
		}),
		income: newMemRepo(func(id int64, in IncomeInput) Income {
			return Income{ID: id, Kind: in.Kind, Source: in.Source, AmountMinor: in.AmountMinor, ReceivedOn: in.ReceivedOn, Note: in.Note}
		}),
		expenses: newMemRepo(func(id int64, in ExpenseInput) Expense {
			return Expense{ID: id, CategoryID: in.CategoryID, AmountMinor: in.AmountMinor, SpentOn: in.SpentOn, Note: in.Note}
		}),
		investments: newMemRepo(func(id int64, in InvestmentInput) Investment {
			return Investment{ID: id, Name: in.Name, Type: in.Type, AmountMinor: in.AmountMinor, InvestedOn: in.InvestedOn}
		}),
		savings: newMemRepo(func(id int64, in SavingInput) Saving {
			return Saving{ID: id, AccountID: in.AccountID, AmountMinor: in.AmountMinor, SavedOn: in.SavedOn}
		}),
	}
	f.categories.check = func(in CategoryInput) error {
		if strings.EqualFold(in.Name, "food") {
			return ErrDuplicateName
		}
		return nil
	}
	f.expenses.check = func(in ExpenseInput) error {
		if in.CategoryID != nil && *in.CategoryID != 1 {
			return ErrUnknownReference
		}
		return nil
	}
	return f
}

var testNow = time.Date(2026, 3, 27, 22, 30, 0, 0, time.UTC)

func newFakeHandler() (http.Handler, *fakeStore) {
	store := newFakeStore()
	h := NewHandler(store)
	h.now = func() time.Time { return testNow }
	mux := http.NewServeMux()
	h.Register(mux)
	return mux, store
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestHandlerStatusCodes(t *testing.T) {
	h, store := newFakeHandler()
	store.expenses.items[7] = Expense{ID: 7}
	long := strings.Repeat("x", maxBodyBytes+10)
	okExpense := `{"amount_minor":15000,"spent_on":"2026-03-27","category_id":1}`

	tests := []struct {
		name, method, path, body string
		want                     int
	}{
		{"create ok", "POST", "/fintrack/expenses", okExpense, 201},
		{"create no category ok", "POST", "/fintrack/expenses", `{"amount_minor":1,"spent_on":"2026-03-27"}`, 201},
		{"create malformed JSON", "POST", "/fintrack/expenses", `{"amount_minor":`, 400},
		{"create unknown field", "POST", "/fintrack/expenses", `{"amount":5,"spent_on":"2026-03-27"}`, 400},
		{"create trailing data", "POST", "/fintrack/expenses", okExpense + ` {}`, 400},
		{"create zero amount", "POST", "/fintrack/expenses", `{"amount_minor":0,"spent_on":"2026-03-27"}`, 400},
		{"create fractional amount", "POST", "/fintrack/expenses", `{"amount_minor":1.5,"spent_on":"2026-03-27"}`, 400},
		{"create bad date", "POST", "/fintrack/expenses", `{"amount_minor":5,"spent_on":"tomorrow"}`, 400},
		{"create unknown category", "POST", "/fintrack/expenses", `{"amount_minor":5,"spent_on":"2026-03-27","category_id":9}`, 400},
		{"create oversized body", "POST", "/fintrack/expenses", `{"note":"` + long + `"}`, 400},
		{"replace ok", "PUT", "/fintrack/expenses/7", okExpense, 200},
		{"replace missing", "PUT", "/fintrack/expenses/99", okExpense, 404},
		{"replace bad id", "PUT", "/fintrack/expenses/abc", okExpense, 400},
		{"replace invalid body", "PUT", "/fintrack/expenses/7", `{"amount_minor":-1,"spent_on":"2026-03-27"}`, 400},
		{"delete ok", "DELETE", "/fintrack/expenses/7", "", 204},
		{"delete again", "DELETE", "/fintrack/expenses/7", "", 404},
		{"delete bad id", "DELETE", "/fintrack/expenses/0", "", 400},
		{"category duplicate", "POST", "/fintrack/categories", `{"name":"FOOD"}`, 409},
		{"category ok", "POST", "/fintrack/categories", `{"name":"Rent","color":"#1d4ed8"}`, 201},
		{"category bad color", "POST", "/fintrack/categories", `{"name":"Rent","color":"blue"}`, 400},
		{"income ok", "POST", "/fintrack/income", `{"kind":"earned","source":"Salary","amount_minor":9000000,"received_on":"2026-03-01"}`, 201},
		{"income bad kind", "POST", "/fintrack/income", `{"kind":"loan","source":"Bank","amount_minor":5,"received_on":"2026-03-01"}`, 400},
		{"investment ok", "POST", "/fintrack/investments", `{"name":"Nifty fund","type":"mutual_fund","amount_minor":500000,"invested_on":"2026-03-05"}`, 201},
		{"saving ok", "POST", "/fintrack/savings", `{"amount_minor":100000,"saved_on":"2026-03-05"}`, 201},
		{"account ok", "POST", "/fintrack/accounts", `{"name":"HDFC","kind":"bank","balance_minor":0}`, 201},
		{"list ok", "GET", "/fintrack/expenses", "", 200},
		{"list bad limit", "GET", "/fintrack/expenses?limit=0", "", 400},
		{"list limit too big", "GET", "/fintrack/expenses?limit=201", "", 400},
		{"list bad offset", "GET", "/fintrack/expenses?offset=-1", "", 400},
		{"list bad from", "GET", "/fintrack/expenses?from=yesterday", "", 400},
		{"list from after to", "GET", "/fintrack/expenses?from=2026-03-10&to=2026-03-01", "", 400},
		{"list bad category", "GET", "/fintrack/expenses?category_id=x", "", 400},
		{"list bad kind", "GET", "/fintrack/income?kind=loan", "", 400},
		{"list bad type", "GET", "/fintrack/investments?type=lottery", "", 400},
		{"wrong method", "PATCH", "/fintrack/expenses/7", okExpense, 405},
		{"unknown collection", "GET", "/fintrack/nothing", "", 404},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if rec := do(h, tc.method, tc.path, tc.body); rec.Code != tc.want {
				t.Fatalf("%s %s: got %d, want %d (%s)", tc.method, tc.path, rec.Code, tc.want, rec.Body)
			}
		})
	}
}

func TestListShape(t *testing.T) {
	h, store := newFakeHandler()

	rec := do(h, "GET", "/fintrack/income", "")
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("empty list should be [], got %d %q", rec.Code, rec.Body)
	}
	if rec.Header().Get("X-Total-Count") != "40" {
		t.Fatalf("X-Total-Count = %q", rec.Header().Get("X-Total-Count"))
	}

	do(h, "GET", "/fintrack/income?from=2026-03-01&to=2026-03-31&kind=other&limit=5&offset=10", "")
	f := store.income.lastF
	if f.From != "2026-03-01" || f.To != "2026-03-31" || f.Kind != "other" || f.Limit != 5 || f.Offset != 10 {
		t.Fatalf("filter not passed through: %+v", f)
	}

	do(h, "GET", "/fintrack/expenses?category_id=3", "")
	if c := store.expenses.lastF.CategoryID; c == nil || *c != 3 {
		t.Fatalf("category filter not passed through: %+v", store.expenses.lastF)
	}
	do(h, "GET", "/fintrack/savings", "")
	if store.savings.lastF.Limit != defaultLimit {
		t.Fatalf("default limit = %d", store.savings.lastF.Limit)
	}
}

func TestCreateReturnsRecord(t *testing.T) {
	h, _ := newFakeHandler()
	rec := do(h, "POST", "/fintrack/income", `{"kind":"other","source":"  Gift ","amount_minor":250000,"received_on":"2026-03-02"}`)
	var got Income
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != 1 || got.Source != "Gift" || got.AmountMinor != 250000 {
		t.Fatalf("got %+v (source should be trimmed)", got)
	}
}

func TestInternalErrorsAreHidden(t *testing.T) {
	h, store := newFakeHandler()
	store.expenses.failAll = errors.New("pq: password authentication failed for user selfops")
	for _, req := range [][3]string{
		{"GET", "/fintrack/expenses", ""},
		{"POST", "/fintrack/expenses", `{"amount_minor":1,"spent_on":"2026-03-27"}`},
	} {
		rec := do(h, req[0], req[1], req[2])
		if rec.Code != 500 || strings.Contains(rec.Body.String(), "password") {
			t.Fatalf("%s: got %d %q", req[0], rec.Code, rec.Body)
		}
	}
}

func TestSummaryHandler(t *testing.T) {
	h, store := newFakeHandler()
	store.summary = Summary{ExpenseMinor: 42}

	rec := do(h, "GET", "/fintrack/summary?from=2026-03-01&to=2026-03-31&today=2026-03-27", "")
	if rec.Code != 200 {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if q := store.summaryQ; q.From != "2026-03-01" || q.To != "2026-03-31" || q.Today != "2026-03-27" {
		t.Fatalf("query not passed through: %+v", q)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["expense_minor"] != float64(42) {
		t.Fatalf("body: %v", got)
	}

	// No parameters: all time, today from the server clock.
	do(h, "GET", "/fintrack/summary", "")
	if q := store.summaryQ; q.From != "" || q.To != "" || q.Today != "2026-03-27" {
		t.Fatalf("defaults: %+v", q)
	}

	for _, bad := range []string{"from=x", "to=2026-13-01", "today=now", "from=2026-04-01&to=2026-03-01"} {
		before := store.summaryRuns
		if rec := do(h, "GET", "/fintrack/summary?"+bad, ""); rec.Code != 400 || store.summaryRuns != before {
			t.Errorf("%s: got %d, store called: %v", bad, rec.Code, store.summaryRuns != before)
		}
	}

	store.summaryErr = errors.New("db down")
	if rec := do(h, "GET", "/fintrack/summary", ""); rec.Code != 500 || strings.Contains(rec.Body.String(), "db down") {
		t.Fatalf("got %d %q", rec.Code, rec.Body)
	}
}
