package fintrack

import (
	"strings"
	"testing"
	"time"
)

func ptr[T any](v T) *T { return &v }

func day(s string) time.Time {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestCleanRejectsBadInput(t *testing.T) {
	long := strings.Repeat("x", 501)
	id := ptr(int64(1))
	zero := ptr(int64(0))
	tests := []struct {
		name string
		run  func() error
		want string // part of the error message ("" = must succeed)
	}{
		// Expenses: a category is required now.
		{"expense ok", func() error {
			_, err := ExpenseInput{CategoryID: id, AmountMinor: 1, SpentOn: "2026-03-27"}.Clean()
			return err
		}, ""},
		{"expense needs category", func() error {
			_, err := ExpenseInput{AmountMinor: 1, SpentOn: "2026-03-27"}.Clean()
			return err
		}, "category_id"},
		{"expense zero amount", func() error {
			_, err := ExpenseInput{CategoryID: id, AmountMinor: 0, SpentOn: "2026-03-27"}.Clean()
			return err
		}, "amount_minor"},
		{"expense huge amount", func() error {
			_, err := ExpenseInput{CategoryID: id, AmountMinor: maxMinor + 1, SpentOn: "2026-03-27"}.Clean()
			return err
		}, "amount_minor"},
		{"expense max amount", func() error {
			_, err := ExpenseInput{CategoryID: id, AmountMinor: maxMinor, SpentOn: "2026-03-27"}.Clean()
			return err
		}, ""},
		{"expense impossible date", func() error {
			_, err := ExpenseInput{CategoryID: id, AmountMinor: 1, SpentOn: "2026-02-30"}.Clean()
			return err
		}, "spent_on"},
		{"expense year out of range", func() error {
			_, err := ExpenseInput{CategoryID: id, AmountMinor: 1, SpentOn: "1999-12-31"}.Clean()
			return err
		}, "years"},
		{"expense bad account id", func() error {
			_, err := ExpenseInput{CategoryID: id, AccountID: zero, AmountMinor: 1, SpentOn: "2026-03-27"}.Clean()
			return err
		}, "account_id"},
		{"expense long note", func() error {
			_, err := ExpenseInput{CategoryID: id, AmountMinor: 1, SpentOn: "2026-03-27", Note: long}.Clean()
			return err
		}, "note"},

		// Income kinds and what each one needs.
		{"earned ok", func() error {
			_, err := IncomeInput{Kind: "earned", SourceID: id, AmountMinor: 5000000, ReceivedOn: "2026-03-01"}.Clean()
			return err
		}, ""},
		{"earned needs source", func() error {
			_, err := IncomeInput{Kind: "earned", AmountMinor: 1, ReceivedOn: "2026-03-01"}.Clean()
			return err
		}, "source_id"},
		{"earned rejects holding", func() error {
			_, err := IncomeInput{Kind: "earned", SourceID: id, HoldingID: id, AmountMinor: 1, ReceivedOn: "2026-03-01"}.Clean()
			return err
		}, "holding_id"},
		{"loan is not an income kind", func() error {
			_, err := IncomeInput{Kind: "loan", SourceID: id, AmountMinor: 1, ReceivedOn: "2026-03-01"}.Clean()
			return err
		}, "kind"},
		{"return needs holding", func() error {
			_, err := IncomeInput{Kind: "return", AmountMinor: 1, ReceivedOn: "2026-03-01"}.Clean()
			return err
		}, "holding_id"},
		{"return ok", func() error {
			_, err := IncomeInput{Kind: "return", HoldingID: id, AccountID: id, AmountMinor: 1, ReceivedOn: "2026-03-01"}.Clean()
			return err
		}, ""},
		{"return rejects source", func() error {
			_, err := IncomeInput{Kind: "return", HoldingID: id, SourceID: id, AmountMinor: 1, ReceivedOn: "2026-03-01"}.Clean()
			return err
		}, "source_id"},
		{"refund needs category", func() error {
			_, err := IncomeInput{Kind: "refund", AmountMinor: 1, ReceivedOn: "2026-03-01"}.Clean()
			return err
		}, "category_id"},
		{"refund ok", func() error {
			_, err := IncomeInput{Kind: "refund", CategoryID: id, AmountMinor: 1, ReceivedOn: "2026-03-01"}.Clean()
			return err
		}, ""},

		// Holdings and their transactions.
		{"holding bad type", func() error {
			_, err := HoldingInput{Name: "x", Type: "lottery"}.Clean()
			return err
		}, "type"},
		{"holding negative value", func() error {
			_, err := HoldingInput{Name: "x", Type: "gold", CurrentValueMinor: ptr(int64(-1))}.Clean()
			return err
		}, "current_value_minor"},
		{"holding zero value ok", func() error {
			_, err := HoldingInput{Name: "x", Type: "crypto", CurrentValueMinor: ptr(int64(0))}.Clean()
			return err
		}, ""},
		{"holding FD with rate and maturity", func() error {
			_, err := HoldingInput{Name: "SBI FD", Type: "fixed_deposit", InterestRateBP: ptr(725), MaturityDate: ptr("2027-06-30")}.Clean()
			return err
		}, ""},
		{"holding rate too high", func() error {
			_, err := HoldingInput{Name: "x", Type: "fixed_deposit", InterestRateBP: ptr(10001)}.Clean()
			return err
		}, "interest_rate_bp"},
		{"holding bad maturity", func() error {
			_, err := HoldingInput{Name: "x", Type: "fixed_deposit", MaturityDate: ptr("soon")}.Clean()
			return err
		}, "maturity_date"},
		{"buy ok", func() error {
			_, err := InvestmentInput{HoldingID: id, Kind: "buy", AmountMinor: 1, TxnOn: "2026-03-01"}.Clean()
			return err
		}, ""},
		{"sell ok", func() error {
			_, err := InvestmentInput{HoldingID: id, Kind: "sell", AccountID: id, AmountMinor: 1, TxnOn: "2026-03-01"}.Clean()
			return err
		}, ""},
		{"investment needs holding", func() error {
			_, err := InvestmentInput{Kind: "buy", AmountMinor: 1, TxnOn: "2026-03-01"}.Clean()
			return err
		}, "holding_id"},
		{"investment bad kind", func() error {
			_, err := InvestmentInput{HoldingID: id, Kind: "gift", AmountMinor: 1, TxnOn: "2026-03-01"}.Clean()
			return err
		}, "kind"},

		// Accounts.
		{"bank overdraft ok", func() error {
			_, err := AccountInput{Name: "HDFC", Kind: "bank", OpeningBalanceMinor: -500}.Clean()
			return err
		}, ""},
		{"credit card owed ok", func() error {
			_, err := AccountInput{Name: "Card", Kind: "credit_card", OpeningBalanceMinor: 12000}.Clean()
			return err
		}, ""},
		{"credit card owed cannot be negative", func() error {
			_, err := AccountInput{Name: "Card", Kind: "credit_card", OpeningBalanceMinor: -1}.Clean()
			return err
		}, "opening_balance_minor"},
		{"account bad kind", func() error {
			_, err := AccountInput{Name: "HDFC", Kind: "vault"}.Clean()
			return err
		}, "kind"},
		{"reconcile needs a date", func() error {
			_, err := ReconcileInput{BalanceMinor: 5}.Clean()
			return err
		}, "checked_on"},

		// Savings, transfers.
		{"saving needs account", func() error {
			_, err := SavingInput{AmountMinor: 1, SavedOn: "2026-03-01"}.Clean()
			return err
		}, "account_id"},
		{"saving from and to differ", func() error {
			_, err := SavingInput{AccountID: id, FromAccountID: id, AmountMinor: 1, SavedOn: "2026-03-01"}.Clean()
			return err
		}, "different"},
		{"saving ok", func() error {
			_, err := SavingInput{AccountID: id, FromAccountID: ptr(int64(2)), AmountMinor: 1, SavedOn: "2026-03-01"}.Clean()
			return err
		}, ""},
		{"transfer to itself", func() error {
			_, err := TransferInput{FromAccountID: id, ToAccountID: id, AmountMinor: 1, TransferredOn: "2026-03-01"}.Clean()
			return err
		}, "different"},
		{"transfer needs both", func() error {
			_, err := TransferInput{FromAccountID: id, AmountMinor: 1, TransferredOn: "2026-03-01"}.Clean()
			return err
		}, "to_account_id"},
		{"transfer ok", func() error {
			_, err := TransferInput{FromAccountID: id, ToAccountID: ptr(int64(2)), AmountMinor: 1, TransferredOn: "2026-03-01"}.Clean()
			return err
		}, ""},

		// Budgets, recurring.
		{"budget ok", func() error {
			_, err := BudgetInput{CategoryID: id, AmountMinor: 1}.Clean()
			return err
		}, ""},
		{"budget needs category", func() error {
			_, err := BudgetInput{AmountMinor: 1}.Clean()
			return err
		}, "category_id"},
		{"recurring expense ok", func() error {
			_, err := RecurringInput{Name: "Rent", Kind: "expense", AmountMinor: 1, Frequency: "monthly", NextDueOn: "2026-04-01", CategoryID: id}.Clean()
			return err
		}, ""},
		{"recurring expense needs category", func() error {
			_, err := RecurringInput{Name: "Rent", Kind: "expense", AmountMinor: 1, Frequency: "monthly", NextDueOn: "2026-04-01"}.Clean()
			return err
		}, "category_id"},
		{"recurring SIP needs holding", func() error {
			_, err := RecurringInput{Name: "SIP", Kind: "investment", AmountMinor: 1, Frequency: "monthly", NextDueOn: "2026-04-01"}.Clean()
			return err
		}, "holding_id"},
		{"recurring salary needs source", func() error {
			_, err := RecurringInput{Name: "Pay", Kind: "income", AmountMinor: 1, Frequency: "monthly", NextDueOn: "2026-04-01"}.Clean()
			return err
		}, "source_id"},
		{"recurring bad frequency", func() error {
			_, err := RecurringInput{Name: "x", Kind: "expense", AmountMinor: 1, Frequency: "daily", NextDueOn: "2026-04-01", CategoryID: id}.Clean()
			return err
		}, "frequency"},

		// Categories and sources.
		{"category blank name", func() error {
			_, err := CategoryInput{Name: " "}.Clean()
			return err
		}, "name"},
		{"category bad color", func() error {
			_, err := CategoryInput{Name: "Food", Color: ptr("red")}.Clean()
			return err
		}, "color"},
		{"source ok", func() error {
			_, err := IncomeSourceInput{Name: "Salary", Kind: "earned"}.Clean()
			return err
		}, ""},
		{"source bad kind", func() error {
			_, err := IncomeSourceInput{Name: "Salary", Kind: "refund"}.Clean()
			return err
		}, "kind"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run()
			switch {
			case tc.want == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tc.want != "" && err == nil:
				t.Fatalf("expected an error mentioning %q", tc.want)
			case tc.want != "" && !strings.Contains(err.Error(), tc.want):
				t.Fatalf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}

func TestCleanTrimsText(t *testing.T) {
	in, err := CategoryInput{Name: "  Food  "}.Clean()
	if err != nil {
		t.Fatal(err)
	}
	if in.Name != "Food" {
		t.Fatalf("got %q", in.Name)
	}
	ex, err := ExpenseInput{CategoryID: ptr(int64(1)), AmountMinor: 1, SpentOn: "2026-03-01", Note: " hi "}.Clean()
	if err != nil || ex.Note != "hi" {
		t.Fatalf("got %q / %v", ex.Note, err)
	}
}

func TestSummaryFinish(t *testing.T) {
	// Refunds reduce spending; they are not income.
	s := Summary{IncomeEarnedMinor: 100, IncomeOtherMinor: 20, IncomeReturnMinor: 5, RefundMinor: 10,
		ExpenseGrossMinor: 60, InvestmentBuyMinor: 30, InvestmentSellMinor: 0, SavingMinor: 10}
	s.Finish()
	if s.IncomeMinor != 125 || s.ExpenseMinor != 50 || s.InvestmentMinor != 30 || s.UnallocatedMinor != 125-50-30-10 {
		t.Fatalf("got %+v", s)
	}
	if s.FromExistingMinor != 0 {
		t.Fatalf("FromExisting = %d", s.FromExistingMinor)
	}
	if s.SavingsRateBP == nil || *s.SavingsRateBP != 6000 { // (125-50)/125
		t.Fatalf("savings rate = %v", s.SavingsRateBP)
	}

	// Spending paid from money you already had is reported separately.
	s = Summary{IncomeEarnedMinor: 10, ExpenseGrossMinor: 25}
	s.Finish()
	if s.UnallocatedMinor != -15 || s.FromExistingMinor != 15 {
		t.Fatalf("unallocated %d, from existing %d", s.UnallocatedMinor, s.FromExistingMinor)
	}

	// Selling a holding funds spending: net investing is negative.
	s = Summary{ExpenseGrossMinor: 40, InvestmentSellMinor: 100, InvestmentBuyMinor: 20}
	s.Finish()
	if s.InvestmentMinor != -80 || s.UnallocatedMinor != 40 {
		t.Fatalf("sell: investment %d, unallocated %d", s.InvestmentMinor, s.UnallocatedMinor)
	}
}

func TestSavingsRate(t *testing.T) {
	if SavingsRate(0, 50) != nil {
		t.Fatal("no income means no rate")
	}
	if r := SavingsRate(1000, 1500); r == nil || *r != -5000 {
		t.Fatalf("overspending should be negative: %v", r)
	}
	if r := SavingsRate(1000, 0); r == nil || *r != 10000 {
		t.Fatalf("got %v", r)
	}
}

func TestFinishAccountsNetWorth(t *testing.T) {
	s := Summary{
		InvestmentValueMinor: 5000,
		Accounts: []Account{
			{BalanceMinor: 10000},                  // bank
			{BalanceMinor: -3000, Liability: true}, // credit card owed
			{BalanceMinor: -500},                   // overdrawn bank
			{BalanceMinor: 700},                    // wallet
		},
	}
	s.FinishAccounts()
	if s.AssetsMinor != 10700 || s.LiabilitiesMinor != 3500 || s.BankTotalMinor != 7200 || s.NetWorthMinor != 10700+5000-3500 {
		t.Fatalf("got %+v", s)
	}
}

func TestAverageMonthly(t *testing.T) {
	tests := []struct {
		name               string
		completed, current int64
		first, today       string
		want               int64
		wantMonths         int
		wantPartial        bool
	}{
		// With no completed month, the average is the month so far, flagged partial.
		{"first month only", 0, 3000, "2026-03-05", "2026-03-27", 3000, 0, true},
		// A partial current month does not drag the average down: Jan and Feb only.
		{"early in the month", 6000, 50, "2026-01-20", "2026-03-02", 3000, 2, false},
		{"three completed months", 9000, 777, "2025-12-20", "2026-03-27", 3000, 3, false},
		{"history older than the window uses 12 months", 12000, 0, "2020-01-01", "2026-03-27", 1000, 12, false},
		{"first expense on window start", 12000, 0, "2025-03-01", "2026-03-27", 1000, 12, false},
		{"rounds to nearest", 100, 0, "2025-12-01", "2026-03-10", 33, 3, false},  // Dec, Jan, Feb: 33.33
		{"rounds half up", 5, 0, "2026-01-01", "2026-03-10", 3, 2, false},        // 2.5
		{"across new year", 4000, 1, "2025-11-15", "2026-01-02", 2000, 2, false}, // Nov, Dec
		{"no spending", 0, 0, "2026-01-01", "2026-03-10", 0, 2, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, months, partial := AverageMonthly(tc.completed, tc.current, day(tc.first), day(tc.today))
			if got != tc.want || months != tc.wantMonths || partial != tc.wantPartial {
				t.Fatalf("got %d over %d months (partial %v), want %d over %d (partial %v)",
					got, months, partial, tc.want, tc.wantMonths, tc.wantPartial)
			}
		})
	}
}

func TestAverageWindowStart(t *testing.T) {
	for today, want := range map[string]string{
		"2026-03-27": "2025-03-01",
		"2026-12-06": "2025-12-01",
		"2026-01-01": "2025-01-01",
	} {
		if got := AverageWindowStart(day(today)).Format(dateLayout); got != want {
			t.Errorf("today %s: got %s, want %s", today, got, want)
		}
	}
}

func TestNextDue(t *testing.T) {
	tests := []struct {
		from, frequency string
		anchor          int
		want            string
	}{
		{"2026-03-10", "weekly", 10, "2026-03-17"},
		{"2026-03-10", "monthly", 10, "2026-04-10"},
		{"2026-12-15", "monthly", 15, "2027-01-15"},
		{"2026-01-31", "monthly", 31, "2026-02-28"}, // short month: last day
		{"2026-02-28", "monthly", 31, "2026-03-31"}, // and back to the anchor
		{"2028-01-31", "monthly", 31, "2028-02-29"}, // leap year
		{"2026-03-10", "yearly", 10, "2027-03-10"},
		{"2028-02-29", "yearly", 29, "2029-02-28"},
	}
	for _, tc := range tests {
		if got := NextDue(day(tc.from), tc.frequency, tc.anchor).Format(dateLayout); got != tc.want {
			t.Errorf("NextDue(%s, %s, %d) = %s, want %s", tc.from, tc.frequency, tc.anchor, got, tc.want)
		}
	}
}
