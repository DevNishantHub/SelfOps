package chat

import (
	"context"
	"github.com/DevNishantHub/SelfOps/Backend/internal/fintrack"
	"testing"
)

type chatRefs[In, Out any] struct {
	fintrack.Repo[In, Out]
	rows []Out
}

func (r chatRefs[In, Out]) List(context.Context, fintrack.ListFilter) ([]Out, int, error) {
	return r.rows, len(r.rows), nil
}

type chatExpenses struct {
	fintrack.Repo[fintrack.ExpenseInput, fintrack.Expense]
	record fintrack.Expense
}

func (r *chatExpenses) Create(_ context.Context, in fintrack.ExpenseInput) (fintrack.Expense, error) {
	r.record = fintrack.Expense{ID: 1, AmountMinor: in.AmountMinor, CategoryID: in.CategoryID, SpentOn: in.SpentOn, Note: in.Note}
	return r.record, nil
}
func (r *chatExpenses) Get(context.Context, int64) (fintrack.Expense, error) { return r.record, nil }
func (r *chatExpenses) Replace(ctx context.Context, _ int64, in fintrack.ExpenseInput) (fintrack.Expense, error) {
	return r.Create(ctx, in)
}
func (r *chatExpenses) List(context.Context, fintrack.ListFilter) ([]fintrack.Expense, int, error) {
	return []fintrack.Expense{r.record}, 1, nil
}

type chatFinance struct {
	fintrack.Store
	expenses chatExpenses
}

func (f *chatFinance) Expenses() fintrack.Repo[fintrack.ExpenseInput, fintrack.Expense] {
	return &f.expenses
}
func (f *chatFinance) Categories() fintrack.Repo[fintrack.CategoryInput, fintrack.Category] {
	return chatRefs[fintrack.CategoryInput, fintrack.Category]{rows: []fintrack.Category{{ID: 3, Name: "Food"}}}
}
func (f *chatFinance) Accounts() fintrack.Repo[fintrack.AccountInput, fintrack.Account] {
	return chatRefs[fintrack.AccountInput, fintrack.Account]{}
}
func TestFinanceConversation(t *testing.T) {
	g := &fakeGemini{script: []string{
		callResponse("draft_entry", `{"collection":"expenses","amount":12.34,"category":"food"}`, "1"),
		callResponse("add_expense", `{"amount":12.34,"category":"FOOD","note":" lunch "}`, "2"),
		callResponse("list_records", `{"collection":"expenses","lookup_only":true}`, "3"),
		callResponse("update_record", `{"collection":"expenses","id":1,"amount":21.09}`, "4"),
		callResponse("list_records", `{"collection":"expenses"}`, "5"),
		textResponse("Saved.")}}
	a := newAgent(t, g, &fakeStore{})
	f := &chatFinance{}
	a.Finance = f
	result, err := a.Reply(context.Background(), userSays("record lunch"), "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Widgets) != 2 || result.Widgets[0].Kind != "draft_entry" || result.Widgets[1].Kind != "list_records" || len(result.Actions) != 2 {
		t.Fatalf("unexpected cards: %+v", result)
	}
	row := f.expenses.record
	if row.AmountMinor != 2109 || row.Note != "lunch" || row.CategoryID == nil || *row.CategoryID != 3 || row.SpentOn == "" {
		t.Fatalf("lost fields: %+v", row)
	}
}
func TestMoneyPrecision(t *testing.T) {
	for _, n := range []float64{1.001, 1e12} {
		if _, err := minor(n); err == nil {
			t.Errorf("accepted %v", n)
		}
	}
}

func (s *chatFinance) Atomic(ctx context.Context, fn func(fintrack.Store) error) error { return fn(s) }
