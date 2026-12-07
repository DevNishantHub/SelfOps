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

func (m *memRepo[In, Out]) Get(_ context.Context, id int64) (Out, error) {
	v, ok := m.items[id]
	if !ok {
		return v, ErrNotFound
	}
	return v, m.failAll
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
	sources     *memRepo[IncomeSourceInput, IncomeSource]
	accounts    *memRepo[AccountInput, Account]
	income      *memRepo[IncomeInput, Income]
	expenses    *memRepo[ExpenseInput, Expense]
	holdings    *memRepo[HoldingInput, Holding]
	investments *memRepo[InvestmentInput, Investment]
	savings     *memRepo[SavingInput, Saving]
	transfers   *memRepo[TransferInput, Transfer]
	budgets     *memRepo[BudgetInput, Budget]
	recurring   *memRepo[RecurringInput, Recurring]

	summary     Summary
	summaryErr  error
	summaryQ    SummaryQuery
	summaryRuns int

	reconcileID  int64
	reconcileIn  ReconcileInput
	runToday     string
	runCreated   int
	reassignedID int64
	reassignedTo *int64
	orphaned     bool
}

func (f *fakeStore) Categories() Repo[CategoryInput, Category] { return reassignRepo{f.categories, f} }
func (f *fakeStore) IncomeSources() Repo[IncomeSourceInput, IncomeSource] {
	return f.sources
}
func (f *fakeStore) Accounts() Repo[AccountInput, Account]          { return f.accounts }
func (f *fakeStore) Income() Repo[IncomeInput, Income]              { return f.income }
func (f *fakeStore) Expenses() Repo[ExpenseInput, Expense]          { return f.expenses }
func (f *fakeStore) Holdings() Repo[HoldingInput, Holding]          { return f.holdings }
func (f *fakeStore) Investments() Repo[InvestmentInput, Investment] { return f.investments }
func (f *fakeStore) Savings() Repo[SavingInput, Saving]             { return f.savings }
func (f *fakeStore) Transfers() Repo[TransferInput, Transfer]       { return f.transfers }
func (f *fakeStore) Budgets() Repo[BudgetInput, Budget]             { return f.budgets }
func (f *fakeStore) Recurring() Repo[RecurringInput, Recurring]     { return f.recurring }

func (f *fakeStore) Reconcile(_ context.Context, id int64, in ReconcileInput) (Reconciliation, error) {
	f.reconcileID, f.reconcileIn = id, in
	if id == 404 {
		return Reconciliation{}, ErrNotFound
	}
	return Reconciliation{EnteredMinor: in.BalanceMinor, DriftMinor: 5}, nil
}

func (f *fakeStore) RunRecurring(_ context.Context, today string) (int, error) {
	f.runToday = today
	return f.runCreated, nil
}

func (f *fakeStore) Summary(_ context.Context, q SummaryQuery) (Summary, error) {
	f.summaryQ = q
	f.summaryRuns++
	return f.summary, f.summaryErr
}

// reassignRepo gives the categories repo the Reassigner behaviour the real one has.
type reassignRepo struct {
	*memRepo[CategoryInput, Category]
	f *fakeStore
}

func (r reassignRepo) DeleteReassign(_ context.Context, id int64, to *int64, orphan bool) error {
	r.f.reassignedID, r.f.reassignedTo, r.f.orphaned = id, to, orphan
	if to == nil && !orphan && id == 5 {
		return ErrInUse // category 5 still has expenses
	}
	return nil
}

func newFakeStore() *fakeStore {
	f := &fakeStore{
		categories: newMemRepo(func(id int64, in CategoryInput) Category {
			return Category{ID: id, Name: in.Name, Color: in.Color}
		}),
		sources: newMemRepo(func(id int64, in IncomeSourceInput) IncomeSource {
			return IncomeSource{ID: id, Name: in.Name, Kind: in.Kind}
		}),
		accounts: newMemRepo(func(id int64, in AccountInput) Account {
			return Account{ID: id, Name: in.Name, Kind: in.Kind, OpeningBalanceMinor: in.OpeningBalanceMinor, BalanceMinor: in.OpeningBalanceMinor}
		}),
		income: newMemRepo(func(id int64, in IncomeInput) Income {
			return Income{ID: id, Kind: in.Kind, SourceID: in.SourceID, AmountMinor: in.AmountMinor, ReceivedOn: in.ReceivedOn, Note: in.Note}
		}),
		expenses: newMemRepo(func(id int64, in ExpenseInput) Expense {
			return Expense{ID: id, CategoryID: in.CategoryID, AccountID: in.AccountID, AmountMinor: in.AmountMinor, SpentOn: in.SpentOn, Note: in.Note}
		}),
		holdings: newMemRepo(func(id int64, in HoldingInput) Holding {
			return Holding{ID: id, Name: in.Name, Type: in.Type, CurrentValueMinor: in.CurrentValueMinor}
		}),
		investments: newMemRepo(func(id int64, in InvestmentInput) Investment {
			return Investment{ID: id, HoldingID: *in.HoldingID, Kind: in.Kind, AmountMinor: in.AmountMinor, TxnOn: in.TxnOn}
		}),
		savings: newMemRepo(func(id int64, in SavingInput) Saving {
			return Saving{ID: id, AccountID: in.AccountID, FromAccountID: in.FromAccountID, AmountMinor: in.AmountMinor, SavedOn: in.SavedOn}
		}),
		transfers: newMemRepo(func(id int64, in TransferInput) Transfer {
			return Transfer{ID: id, FromAccountID: *in.FromAccountID, ToAccountID: *in.ToAccountID, AmountMinor: in.AmountMinor, TransferredOn: in.TransferredOn}
		}),
		budgets: newMemRepo(func(id int64, in BudgetInput) Budget {
			return Budget{ID: id, CategoryID: *in.CategoryID, AmountMinor: in.AmountMinor}
		}),
		recurring: newMemRepo(func(id int64, in RecurringInput) Recurring {
			return Recurring{ID: id, Name: in.Name, Kind: in.Kind, AmountMinor: in.AmountMinor, Frequency: in.Frequency, NextDueOn: in.NextDueOn, Active: in.Active}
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
		{"create needs a category", "POST", "/fintrack/expenses", `{"amount_minor":1,"spent_on":"2026-03-27"}`, 400},
		{"create malformed JSON", "POST", "/fintrack/expenses", `{"amount_minor":`, 400},
		{"create unknown field", "POST", "/fintrack/expenses", `{"amount":5,"spent_on":"2026-03-27"}`, 400},
		{"create trailing data", "POST", "/fintrack/expenses", okExpense + ` {}`, 400},
		{"create zero amount", "POST", "/fintrack/expenses", `{"amount_minor":0,"spent_on":"2026-03-27","category_id":1}`, 400},
		{"create fractional amount", "POST", "/fintrack/expenses", `{"amount_minor":1.5,"spent_on":"2026-03-27","category_id":1}`, 400},
		{"create bad date", "POST", "/fintrack/expenses", `{"amount_minor":5,"spent_on":"tomorrow","category_id":1}`, 400},
		{"create unknown category", "POST", "/fintrack/expenses", `{"amount_minor":5,"spent_on":"2026-03-27","category_id":9}`, 400},
		{"create oversized body", "POST", "/fintrack/expenses", `{"note":"` + long + `"}`, 400},
		{"replace ok", "PUT", "/fintrack/expenses/7", okExpense, 200},
		{"replace missing", "PUT", "/fintrack/expenses/99", okExpense, 404},
		{"replace bad id", "PUT", "/fintrack/expenses/abc", okExpense, 400},
		{"delete ok", "DELETE", "/fintrack/expenses/7", "", 204},
		{"delete again", "DELETE", "/fintrack/expenses/7", "", 404},
		{"delete bad id", "DELETE", "/fintrack/expenses/0", "", 400},
		{"category duplicate", "POST", "/fintrack/categories", `{"name":"FOOD"}`, 409},
		{"category ok", "POST", "/fintrack/categories", `{"name":"Rent","color":"#1d4ed8"}`, 201},
		{"category bad color", "POST", "/fintrack/categories", `{"name":"Rent","color":"blue"}`, 400},
		{"source ok", "POST", "/fintrack/income-sources", `{"name":"Salary","kind":"earned"}`, 201},
		{"source bad kind", "POST", "/fintrack/income-sources", `{"name":"Salary","kind":"loan"}`, 400},
		{"income ok", "POST", "/fintrack/income", `{"kind":"earned","source_id":1,"amount_minor":9000000,"received_on":"2026-03-01"}`, 201},
		{"income loan is not a kind", "POST", "/fintrack/income", `{"kind":"loan","source_id":1,"amount_minor":5,"received_on":"2026-03-01"}`, 400},
		{"return without holding", "POST", "/fintrack/income", `{"kind":"return","amount_minor":5,"received_on":"2026-03-01"}`, 400},
		{"refund with category", "POST", "/fintrack/income", `{"kind":"refund","category_id":1,"amount_minor":5,"received_on":"2026-03-01"}`, 201},
		{"holding ok", "POST", "/fintrack/holdings", `{"name":"Nifty fund","type":"mutual_fund"}`, 201},
		{"investment buy ok", "POST", "/fintrack/investments", `{"holding_id":1,"kind":"buy","amount_minor":500000,"txn_on":"2026-03-05"}`, 201},
		{"investment sell ok", "POST", "/fintrack/investments", `{"holding_id":1,"kind":"sell","amount_minor":100,"txn_on":"2026-03-06"}`, 201},
		{"investment without holding", "POST", "/fintrack/investments", `{"kind":"buy","amount_minor":500000,"txn_on":"2026-03-05"}`, 400},
		{"saving ok", "POST", "/fintrack/savings", `{"account_id":2,"from_account_id":1,"amount_minor":100000,"saved_on":"2026-03-05"}`, 201},
		{"saving without account", "POST", "/fintrack/savings", `{"amount_minor":100000,"saved_on":"2026-03-05"}`, 400},
		{"transfer ok", "POST", "/fintrack/transfers", `{"from_account_id":1,"to_account_id":2,"amount_minor":100,"transferred_on":"2026-03-05"}`, 201},
		{"transfer to same account", "POST", "/fintrack/transfers", `{"from_account_id":1,"to_account_id":1,"amount_minor":100,"transferred_on":"2026-03-05"}`, 400},
		{"account ok", "POST", "/fintrack/accounts", `{"name":"HDFC","kind":"bank","opening_balance_minor":0}`, 201},
		{"credit card ok", "POST", "/fintrack/accounts", `{"name":"Card","kind":"credit_card","opening_balance_minor":4500}`, 201},
		{"budget ok", "POST", "/fintrack/budgets", `{"category_id":1,"amount_minor":300000}`, 201},
		{"recurring ok", "POST", "/fintrack/recurring", `{"name":"Rent","kind":"expense","amount_minor":1,"frequency":"monthly","next_due_on":"2026-04-01","active":true,"category_id":1}`, 201},
		{"list ok", "GET", "/fintrack/expenses", "", 200},
		{"list bad limit", "GET", "/fintrack/expenses?limit=0", "", 400},
		{"list limit too big", "GET", "/fintrack/expenses?limit=201", "", 400},
		{"list bad offset", "GET", "/fintrack/expenses?offset=-1", "", 400},
		{"list bad from", "GET", "/fintrack/expenses?from=yesterday", "", 400},
		{"list from after to", "GET", "/fintrack/expenses?from=2026-03-10&to=2026-03-01", "", 400},
		{"list bad category", "GET", "/fintrack/expenses?category_id=x", "", 400},
		{"list bad holding", "GET", "/fintrack/investments?holding_id=0", "", 400},
		{"list bad kind", "GET", "/fintrack/income?kind=loan", "", 400},
		{"list bad type", "GET", "/fintrack/holdings?type=lottery", "", 400},
		{"wrong method", "TRACE", "/fintrack/expenses/7", okExpense, 405},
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

func TestDeleteReassign(t *testing.T) {
	h, store := newFakeHandler()

	if rec := do(h, "DELETE", "/fintrack/categories/5", ""); rec.Code != 409 {
		t.Fatalf("a category in use must not be deleted silently: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "DELETE", "/fintrack/categories/5?reassign_to=2", ""); rec.Code != 204 {
		t.Fatalf("reassign: %d %s", rec.Code, rec.Body)
	}
	if store.reassignedID != 5 || store.reassignedTo == nil || *store.reassignedTo != 2 || store.orphaned {
		t.Fatalf("reassign not passed through: %d %v %v", store.reassignedID, store.reassignedTo, store.orphaned)
	}
	if rec := do(h, "DELETE", "/fintrack/categories/5?uncategorize=true", ""); rec.Code != 204 || !store.orphaned {
		t.Fatalf("uncategorize: %d orphaned=%v", rec.Code, store.orphaned)
	}
	if rec := do(h, "DELETE", "/fintrack/categories/5?uncategorize=true&reassign_to=2", ""); rec.Code != 400 {
		t.Fatalf("both options: %d", rec.Code)
	}
	if rec := do(h, "DELETE", "/fintrack/categories/5?reassign_to=0", ""); rec.Code != 400 {
		t.Fatalf("bad reassign_to: %d", rec.Code)
	}
}

func TestReconcileAndRunRecurring(t *testing.T) {
	h, store := newFakeHandler()

	rec := do(h, "POST", "/fintrack/accounts/3/reconcile", `{"balance_minor":125000,"checked_on":"2026-03-27"}`)
	if rec.Code != 200 || store.reconcileID != 3 || store.reconcileIn.BalanceMinor != 125000 {
		t.Fatalf("reconcile: %d %s %+v", rec.Code, rec.Body, store.reconcileIn)
	}
	var got Reconciliation
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.DriftMinor != 5 {
		t.Fatalf("body %s: %v", rec.Body, err)
	}
	if rec := do(h, "POST", "/fintrack/accounts/404/reconcile", `{"balance_minor":1,"checked_on":"2026-03-27"}`); rec.Code != 404 {
		t.Fatalf("missing account: %d", rec.Code)
	}
	if rec := do(h, "POST", "/fintrack/accounts/3/reconcile", `{"balance_minor":1}`); rec.Code != 400 {
		t.Fatalf("missing date: %d", rec.Code)
	}

	store.runCreated = 3
	rec = do(h, "POST", "/fintrack/recurring/run?today=2026-04-02", "")
	if rec.Code != 200 || store.runToday != "2026-04-02" || !strings.Contains(rec.Body.String(), `"created":3`) {
		t.Fatalf("run: %d %s today=%s", rec.Code, rec.Body, store.runToday)
	}
	do(h, "POST", "/fintrack/recurring/run", "")
	if store.runToday != "2026-03-27" {
		t.Fatalf("default today = %s", store.runToday)
	}
	if rec := do(h, "POST", "/fintrack/recurring/run?today=soon", ""); rec.Code != 400 {
		t.Fatalf("bad today: %d", rec.Code)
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

	do(h, "GET", "/fintrack/income?from=2026-03-01&to=2026-03-31&kind=refund&limit=5&offset=10", "")
	f := store.income.lastF
	if f.From != "2026-03-01" || f.To != "2026-03-31" || f.Kind != "refund" || f.Limit != 5 || f.Offset != 10 {
		t.Fatalf("filter not passed through: %+v", f)
	}

	do(h, "GET", "/fintrack/expenses?category_id=3&account_id=4", "")
	if c := store.expenses.lastF; c.CategoryID == nil || *c.CategoryID != 3 || c.AccountID == nil || *c.AccountID != 4 {
		t.Fatalf("filters not passed through: %+v", c)
	}
	do(h, "GET", "/fintrack/investments?holding_id=6&kind=sell", "")
	if c := store.investments.lastF; c.HoldingID == nil || *c.HoldingID != 6 || c.Kind != "sell" {
		t.Fatalf("investment filters not passed through: %+v", c)
	}
	do(h, "GET", "/fintrack/savings", "")
	if store.savings.lastF.Limit != defaultLimit {
		t.Fatalf("default limit = %d", store.savings.lastF.Limit)
	}
}

func TestCreateReturnsRecord(t *testing.T) {
	h, _ := newFakeHandler()
	rec := do(h, "POST", "/fintrack/expenses", `{"category_id":1,"amount_minor":250000,"spent_on":"2026-03-02","note":"  lunch "}`)
	for path, want := range map[string]int{"/fintrack/expenses/1": 200, "/fintrack/expenses/99": 404, "/fintrack/expenses/no": 400} {
		if r := do(h, "GET", path, ""); r.Code != want {
			t.Errorf("GET %s: %d want %d", path, r.Code, want)
		}
	}
	var got Expense
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != 1 || got.Note != "lunch" || got.AmountMinor != 250000 {
		t.Fatalf("got %+v (note should be trimmed)", got)
	}
}

func TestInternalErrorsAreHidden(t *testing.T) {
	h, store := newFakeHandler()
	store.expenses.failAll = errors.New("pq: password authentication failed for user selfops")
	for _, req := range [][3]string{
		{"GET", "/fintrack/expenses", ""},
		{"POST", "/fintrack/expenses", `{"category_id":1,"amount_minor":1,"spent_on":"2026-03-27"}`},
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

func (s *fakeStore) Atomic(ctx context.Context, fn func(Store) error) error { return fn(s) }
func (s *fakeStore) SetBudget(ctx context.Context, in BudgetInput) (Budget, error) {
	return s.budgets.Create(ctx, in)
}
