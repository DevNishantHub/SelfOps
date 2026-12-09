package chat

import (
	"context"

	"time"

	"github.com/DevNishantHub/SelfOps/Backend/internal/fintrack"
)

func financeDeclarations() []functionDecl {
	dates := map[string]any{
		"from": str("First day, YYYY-MM-DD. Leave both dates out for all time."),
		"to":   str("Last day, YYYY-MM-DD, inclusive."),
	}
	return append([]functionDecl{{Name: "finance_summary", Description: "Money totals, budgets and net worth. Dates filter income and spending.", Parameters: obj(nil, dates)}}, recordDeclarations()...)
}

// rupees turns paise into a plain number of rupees for the model.
func rupees(minor int64) float64 { return float64(minor) / 100 }

type financeArgs struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func (t *toolbox) financeSummary(ctx context.Context, args map[string]any) (map[string]any, error) {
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
	// Read-only: recurring rules are applied when the FinTrack dashboard opens,
	// never as a side effect of a question asked in chat.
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
	out["note"] = "Recurring rules that are due are added when the FinTrack dashboard is opened, so very recent recurring entries may not be counted yet."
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
