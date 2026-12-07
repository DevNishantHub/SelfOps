package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/DevNishantHub/SelfOps/Backend/internal/fintrack"
)

// Read-only money tools. The chat agent can look at FinTrack but never change
// it: amounts, balances and budgets are edited on the FinTrack pages.

func financeDeclarations() []functionDecl {
	dates := map[string]any{
		"from": str("First day, YYYY-MM-DD. Leave both dates out for all time."),
		"to":   str("Last day, YYYY-MM-DD, inclusive."),
	}
	return []functionDecl{
		{
			Name: "finance_summary",
			Description: "Money totals for a period: income, spending after refunds, savings rate, spending by category, plus current net worth, account balances and this month's budgets. " +
				"Use for questions like \"how much did I spend on food this month\".",
			Parameters: obj(nil, dates),
		},
		{
			Name:        "list_expenses",
			Description: "List individual expenses, newest first, optionally for one category and period.",
			Parameters: obj(nil, map[string]any{
				"category": str("Only this category (name)."),
				"from":     dates["from"],
				"to":       dates["to"],
				"limit":    num("How many to return (default 20, at most 50)."),
			}),
		},
	}
}

// rupees turns paise into a plain number of rupees for the model.
func rupees(minor int64) float64 { return float64(minor) / 100 }

type financeArgs struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Category string `json:"category"`
	Limit    int    `json:"limit"`
}

func (t *toolbox) financeTool(ctx context.Context, name string, args map[string]any) (map[string]any, error) {
	if t.finance == nil {
		return nil, userError("money tools are not available")
	}
	var a financeArgs
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	for field, v := range map[string]string{"from": a.From, "to": a.To} {
		if v == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", v); err != nil {
			return nil, userError(field + " must be a date like 2026-03-27")
		}
	}
	if a.From != "" && a.To != "" && a.From > a.To {
		return nil, userError("from must not be after to")
	}
	if name == "list_expenses" {
		return t.listExpenses(ctx, a)
	}

	today := t.now().In(t.loc).Format("2006-01-02")
	s, err := t.finance.Summary(ctx, fintrack.SummaryQuery{From: a.From, To: a.To, Today: today})
	if err != nil {
		return nil, err
	}
	cats := make([]map[string]any, 0, len(s.ExpenseByCategory))
	for _, c := range s.ExpenseByCategory {
		cats = append(cats, map[string]any{"category": c.Name, "spent": rupees(c.TotalMinor)})
	}
	budgets := make([]map[string]any, 0, len(s.Budgets))
	for _, b := range s.Budgets {
		budgets = append(budgets, map[string]any{"category": b.Name, "budget": rupees(b.BudgetMinor),
			"spent_this_month": rupees(b.SpentMinor), "remaining": rupees(b.RemainingMinor)})
	}
	accounts := make([]map[string]any, 0, len(s.Accounts))
	for _, ac := range s.Accounts {
		accounts = append(accounts, map[string]any{"name": ac.Name, "kind": ac.Kind, "balance": rupees(ac.BalanceMinor)})
	}
	out := map[string]any{
		"period":               periodText(a.From, a.To),
		"income":               rupees(s.IncomeMinor),
		"spending":             rupees(s.ExpenseMinor),
		"refunds":              rupees(s.RefundMinor),
		"invested_net":         rupees(s.InvestmentMinor),
		"saved":                rupees(s.SavingMinor),
		"paid_from_existing":   rupees(s.FromExistingMinor),
		"spending_by_category": cats,
		"budgets_this_month":   budgets,
		"accounts":             accounts,
		"net_worth":            rupees(s.NetWorthMinor),
		"investments_value":    rupees(s.InvestmentValueMinor),
		"investments_gain":     rupees(s.InvestmentGainMinor),
		"liabilities":          rupees(s.LiabilitiesMinor),
	}
	if s.SavingsRateBP != nil {
		out["savings_rate_percent"] = float64(*s.SavingsRateBP) / 100
	}
	return out, nil
}

func periodText(from, to string) string {
	switch {
	case from == "" && to == "":
		return "all time"
	case from == "":
		return "until " + to
	case to == "":
		return "since " + from
	}
	return from + " to " + to
}

func (t *toolbox) listExpenses(ctx context.Context, a financeArgs) (map[string]any, error) {
	limit := a.Limit
	if limit <= 0 {
		limit = defaultTop
	}
	if limit > maxListed {
		limit = maxListed
	}
	f := fintrack.ListFilter{From: a.From, To: a.To, Limit: limit}
	if name := strings.TrimSpace(a.Category); name != "" {
		cats, _, err := t.finance.Categories().List(ctx, fintrack.ListFilter{Limit: 200})
		if err != nil {
			return nil, err
		}
		var names []string
		for _, c := range cats {
			if strings.EqualFold(c.Name, name) {
				id := c.ID
				f.CategoryID = &id
			}
			names = append(names, c.Name)
		}
		if f.CategoryID == nil {
			return nil, userError(fmt.Sprintf("no expense category named %q. Existing: [%s]", name, strings.Join(names, ", ")))
		}
	}
	items, total, err := t.finance.Expenses().List(ctx, f)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(items))
	var shown int64
	for _, e := range items {
		cat := "Uncategorized"
		if e.CategoryName != nil {
			cat = *e.CategoryName
		}
		rows = append(rows, map[string]any{"date": e.SpentOn, "category": cat, "amount": rupees(e.AmountMinor), "note": e.Note})
		shown += e.AmountMinor
	}
	return map[string]any{"expenses": rows, "matching": total, "shown_total": rupees(shown)}, nil
}
