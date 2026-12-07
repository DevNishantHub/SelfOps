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
	tests := []struct {
		name string
		run  func() error
		want string // part of the error message ("" = must succeed)
	}{
		{"expense ok", func() error {
			_, err := ExpenseInput{AmountMinor: 1, SpentOn: "2026-03-27"}.Clean()
			return err
		}, ""},
		{"expense zero amount", func() error {
			_, err := ExpenseInput{AmountMinor: 0, SpentOn: "2026-03-27"}.Clean()
			return err
		}, "amount_minor"},
		{"expense negative amount", func() error {
			_, err := ExpenseInput{AmountMinor: -5, SpentOn: "2026-03-27"}.Clean()
			return err
		}, "amount_minor"},
		{"expense huge amount", func() error {
			_, err := ExpenseInput{AmountMinor: maxMinor + 1, SpentOn: "2026-03-27"}.Clean()
			return err
		}, "amount_minor"},
		{"expense max amount", func() error {
			_, err := ExpenseInput{AmountMinor: maxMinor, SpentOn: "2026-03-27"}.Clean()
			return err
		}, ""},
		{"expense bad date", func() error {
			_, err := ExpenseInput{AmountMinor: 1, SpentOn: "27/03/2026"}.Clean()
			return err
		}, "spent_on"},
		{"expense impossible date", func() error {
			_, err := ExpenseInput{AmountMinor: 1, SpentOn: "2026-02-30"}.Clean()
			return err
		}, "spent_on"},
		{"expense year out of range", func() error {
			_, err := ExpenseInput{AmountMinor: 1, SpentOn: "1999-12-31"}.Clean()
			return err
		}, "years"},
		{"expense bad category id", func() error {
			_, err := ExpenseInput{CategoryID: ptr(int64(0)), AmountMinor: 1, SpentOn: "2026-03-27"}.Clean()
			return err
		}, "category_id"},
		{"expense long note", func() error {
			_, err := ExpenseInput{AmountMinor: 1, SpentOn: "2026-03-27", Note: long}.Clean()
			return err
		}, "note"},
		{"income ok", func() error {
			_, err := IncomeInput{Kind: "earned", Source: "Salary", AmountMinor: 5000000, ReceivedOn: "2026-03-01"}.Clean()
			return err
		}, ""},
		{"income bad kind", func() error {
			_, err := IncomeInput{Kind: "loan", Source: "x", AmountMinor: 1, ReceivedOn: "2026-03-01"}.Clean()
			return err
		}, "kind"},
		{"income blank source", func() error {
			_, err := IncomeInput{Kind: "other", Source: "   ", AmountMinor: 1, ReceivedOn: "2026-03-01"}.Clean()
			return err
		}, "source"},
		{"investment bad type", func() error {
			_, err := InvestmentInput{Name: "x", Type: "lottery", AmountMinor: 1, InvestedOn: "2026-03-01"}.Clean()
			return err
		}, "type"},
		{"investment negative value", func() error {
			_, err := InvestmentInput{Name: "x", Type: "gold", AmountMinor: 1, CurrentValueMinor: ptr(int64(-1)), InvestedOn: "2026-03-01"}.Clean()
			return err
		}, "current_value_minor"},
		{"investment zero value ok", func() error {
			_, err := InvestmentInput{Name: "x", Type: "crypto", AmountMinor: 1, CurrentValueMinor: ptr(int64(0)), InvestedOn: "2026-03-01"}.Clean()
			return err
		}, ""},
		{"saving bad account id", func() error {
			_, err := SavingInput{AccountID: ptr(int64(-2)), AmountMinor: 1, SavedOn: "2026-03-01"}.Clean()
			return err
		}, "account_id"},
		{"account zero balance ok", func() error {
			_, err := AccountInput{Name: "HDFC", Kind: "bank", BalanceMinor: 0}.Clean()
			return err
		}, ""},
		{"account negative balance", func() error {
			_, err := AccountInput{Name: "HDFC", Kind: "bank", BalanceMinor: -1}.Clean()
			return err
		}, "balance_minor"},
		{"account bad kind", func() error {
			_, err := AccountInput{Name: "HDFC", Kind: "vault"}.Clean()
			return err
		}, "kind"},
		{"category blank name", func() error {
			_, err := CategoryInput{Name: " "}.Clean()
			return err
		}, "name"},
		{"category bad color", func() error {
			_, err := CategoryInput{Name: "Food", Color: ptr("red")}.Clean()
			return err
		}, "color"},
		{"category ok", func() error {
			_, err := CategoryInput{Name: "Food", Color: ptr("#dc1639")}.Clean()
			return err
		}, ""},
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
	in, err := IncomeInput{Kind: "earned", Source: "  Salary  ", AmountMinor: 1, ReceivedOn: "2026-03-01", Note: " hi "}.Clean()
	if err != nil {
		t.Fatal(err)
	}
	if in.Source != "Salary" || in.Note != "hi" {
		t.Fatalf("got %q / %q", in.Source, in.Note)
	}
}

func TestSummaryFinish(t *testing.T) {
	s := Summary{IncomeEarnedMinor: 100, IncomeOtherMinor: 20, ExpenseMinor: 50, InvestmentMinor: 30, SavingMinor: 10}
	s.Finish()
	if s.IncomeMinor != 120 || s.UnallocatedMinor != 30 {
		t.Fatalf("income %d, unallocated %d", s.IncomeMinor, s.UnallocatedMinor)
	}
	s = Summary{IncomeEarnedMinor: 10, ExpenseMinor: 25}
	s.Finish()
	if s.UnallocatedMinor != -15 {
		t.Fatalf("overspending should be negative, got %d", s.UnallocatedMinor)
	}
}

func TestAverageMonthly(t *testing.T) {
	tests := []struct {
		name         string
		total        int64
		first, today string
		want         int64
	}{
		{"first month only", 3000, "2026-03-05", "2026-03-27", 3000},
		{"three months of history", 9000, "2026-01-20", "2026-03-27", 3000}, // Jan, Feb, Mar
		{"history older than the window uses 12 months", 12000, "2020-01-01", "2026-03-27", 1000},
		{"window starts 11 months back", 12000, "2025-04-30", "2026-03-27", 1000}, // Apr..Mar = 12
		{"just inside the window", 12000, "2025-04-01", "2026-03-31", 1000},
		{"just outside the window", 11000, "2025-03-31", "2026-03-01", 11000/12 + 1}, // clamps to Apr..Mar: 12 months; 916.67 rounds to 917
		{"rounds to nearest", 100, "2026-01-01", "2026-03-10", 33},                   // 33.33
		{"rounds half up", 5, "2026-01-01", "2026-02-10", 3},                         // 2.5
		{"across new year", 6000, "2025-11-15", "2026-01-02", 2000},                  // Nov, Dec, Jan
		{"no spending", 0, "2026-01-01", "2026-03-10", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := AverageMonthly(tc.total, day(tc.first), day(tc.today)); got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestAverageWindowStart(t *testing.T) {
	for today, want := range map[string]string{
		"2026-03-27": "2025-04-01",
		"2026-12-06": "2026-01-01",
		"2026-01-01": "2025-02-01",
	} {
		if got := AverageWindowStart(day(today)).Format(dateLayout); got != want {
			t.Errorf("today %s: got %s, want %s", today, got, want)
		}
	}
}
