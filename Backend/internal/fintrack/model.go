// Package fintrack implements the FinTrack backend: income, other money in,
// expenses (by category), investments, savings and bank account balances, plus
// a dashboard summary built from them.
//
// File map:
//
//	model.go     data types, allowed values, input validation and summary maths
//	store.go     Store and Repo interfaces (what the handlers need from a database)
//	postgres.go  Store implementation backed by PostgreSQL
//	handler.go   HTTP handlers and route registration
//	json.go      small JSON request/response helpers
//
// Money is always a whole number of minor units (paise for INR) named
// *_minor, so nothing is ever rounded by floating point. Dates are
// "YYYY-MM-DD" strings: the calendar day the money moved.
package fintrack

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Limits. They mirror the CHECK constraints in migration 0004.
const (
	maxMinor      = 10_000_000_000_000 // 100 billion rupees; far below int64 and JS safe integers
	maxNoteLen    = 500
	maxNameLen    = 50 // category
	maxAccountLen = 80
	maxSourceLen  = 100
	maxHoldingLen = 100

	minYear = 2000
	maxYear = 2100
)

const dateLayout = "2006-01-02"

var colorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// Allowed values. They are also what the frontend offers in its dropdowns.
var (
	IncomeKinds     = []string{"earned", "other"}
	AccountKinds    = []string{"bank", "cash", "wallet", "other"}
	InvestmentTypes = []string{"stocks", "mutual_fund", "fixed_deposit", "gold", "crypto", "real_estate", "retirement", "other"}
)

func oneOf(v string, list []string) bool {
	for _, x := range list {
		if v == x {
			return true
		}
	}
	return false
}

// ValidationError is returned for bad client input; handlers turn it into HTTP 400.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, args ...any) error {
	return &ValidationError{Msg: fmt.Sprintf(format, args...)}
}

// Errors a Store returns for the matching situations; anything else is a server error.
var (
	ErrNotFound         = errors.New("not found")
	ErrDuplicateName    = errors.New("that name is already used")
	ErrUnknownReference = errors.New("category or account does not exist")
)

// ---------------------------------------------------------------------------
// Field checks
// ---------------------------------------------------------------------------

func cleanAmount(v int64) error {
	if v < 1 || v > maxMinor {
		return invalid("amount_minor must be between 1 and %d", int64(maxMinor))
	}
	return nil
}

// cleanDate checks a strict YYYY-MM-DD date in a sane year range.
func cleanDate(field, v string) error {
	t, err := time.Parse(dateLayout, v)
	if err != nil {
		return invalid("%s must be a date like 2026-03-27", field)
	}
	if t.Year() < minYear || t.Year() > maxYear {
		return invalid("%s must be between the years %d and %d", field, minYear, maxYear)
	}
	return nil
}

func cleanText(field, v string, min, max int) (string, error) {
	v = strings.TrimSpace(v)
	if n := len([]rune(v)); n < min || n > max {
		if min == 0 {
			return "", invalid("%s must be at most %d characters", field, max)
		}
		return "", invalid("%s must be %d to %d characters", field, min, max)
	}
	return v, nil
}

func cleanID(field string, id *int64) error {
	if id != nil && *id <= 0 {
		return invalid("%s must be a positive number", field)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Categories
// ---------------------------------------------------------------------------

// Category groups expenses (Food, Rent...).
type Category struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Color     *string   `json:"color"`
	CreatedAt time.Time `json:"created_at"`
}

// CategoryInput is the body of POST/PUT /fintrack/categories.
type CategoryInput struct {
	Name  string  `json:"name"`
	Color *string `json:"color"`
}

// Clean trims and validates the input.
func (in CategoryInput) Clean() (CategoryInput, error) {
	name, err := cleanText("name", in.Name, 1, maxNameLen)
	if err != nil {
		return in, err
	}
	in.Name = name
	if in.Color != nil && !colorPattern.MatchString(*in.Color) {
		return in, invalid("color must look like #1d4ed8")
	}
	return in, nil
}

// ---------------------------------------------------------------------------
// Accounts
// ---------------------------------------------------------------------------

// Account is a bank account, cash pile or wallet with a balance.
type Account struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Kind         string    `json:"kind"`
	BalanceMinor int64     `json:"balance_minor"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// AccountInput is the body of POST/PUT /fintrack/accounts.
type AccountInput struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	BalanceMinor int64  `json:"balance_minor"`
}

// Clean trims and validates the input. A balance of zero is allowed.
func (in AccountInput) Clean() (AccountInput, error) {
	name, err := cleanText("name", in.Name, 1, maxAccountLen)
	if err != nil {
		return in, err
	}
	in.Name = name
	if !oneOf(in.Kind, AccountKinds) {
		return in, invalid("kind must be one of: %s", strings.Join(AccountKinds, ", "))
	}
	if in.BalanceMinor < 0 || in.BalanceMinor > maxMinor {
		return in, invalid("balance_minor must be between 0 and %d", int64(maxMinor))
	}
	return in, nil
}

// ---------------------------------------------------------------------------
// Income (earned income and other money in)
// ---------------------------------------------------------------------------

// Income is one amount of money received.
type Income struct {
	ID          int64  `json:"id"`
	Kind        string `json:"kind"`
	Source      string `json:"source"`
	AmountMinor int64  `json:"amount_minor"`
	ReceivedOn  string `json:"received_on"`
	Note        string `json:"note"`
}

// IncomeInput is the body of POST/PUT /fintrack/income.
type IncomeInput struct {
	Kind        string `json:"kind"`
	Source      string `json:"source"`
	AmountMinor int64  `json:"amount_minor"`
	ReceivedOn  string `json:"received_on"`
	Note        string `json:"note"`
}

// Clean trims and validates the input.
func (in IncomeInput) Clean() (IncomeInput, error) {
	if !oneOf(in.Kind, IncomeKinds) {
		return in, invalid("kind must be one of: %s", strings.Join(IncomeKinds, ", "))
	}
	var err error
	if in.Source, err = cleanText("source", in.Source, 1, maxSourceLen); err != nil {
		return in, err
	}
	if err = cleanAmount(in.AmountMinor); err != nil {
		return in, err
	}
	if err = cleanDate("received_on", in.ReceivedOn); err != nil {
		return in, err
	}
	in.Note, err = cleanText("note", in.Note, 0, maxNoteLen)
	return in, err
}

// ---------------------------------------------------------------------------
// Expenses
// ---------------------------------------------------------------------------

// Expense is one amount of money spent.
type Expense struct {
	ID            int64   `json:"id"`
	CategoryID    *int64  `json:"category_id"`
	CategoryName  *string `json:"category_name"`
	CategoryColor *string `json:"category_color"`
	AmountMinor   int64   `json:"amount_minor"`
	SpentOn       string  `json:"spent_on"`
	Note          string  `json:"note"`
}

// ExpenseInput is the body of POST/PUT /fintrack/expenses.
type ExpenseInput struct {
	CategoryID  *int64 `json:"category_id"`
	AmountMinor int64  `json:"amount_minor"`
	SpentOn     string `json:"spent_on"`
	Note        string `json:"note"`
}

// Clean trims and validates the input.
func (in ExpenseInput) Clean() (ExpenseInput, error) {
	if err := cleanID("category_id", in.CategoryID); err != nil {
		return in, err
	}
	if err := cleanAmount(in.AmountMinor); err != nil {
		return in, err
	}
	if err := cleanDate("spent_on", in.SpentOn); err != nil {
		return in, err
	}
	var err error
	in.Note, err = cleanText("note", in.Note, 0, maxNoteLen)
	return in, err
}

// ---------------------------------------------------------------------------
// Investments
// ---------------------------------------------------------------------------

// Investment is money put into one holding.
type Investment struct {
	ID                int64  `json:"id"`
	Name              string `json:"name"`
	Type              string `json:"type"`
	AmountMinor       int64  `json:"amount_minor"`
	CurrentValueMinor *int64 `json:"current_value_minor"`
	InvestedOn        string `json:"invested_on"`
	Note              string `json:"note"`
}

// InvestmentInput is the body of POST/PUT /fintrack/investments.
type InvestmentInput struct {
	Name              string `json:"name"`
	Type              string `json:"type"`
	AmountMinor       int64  `json:"amount_minor"`
	CurrentValueMinor *int64 `json:"current_value_minor"`
	InvestedOn        string `json:"invested_on"`
	Note              string `json:"note"`
}

// Clean trims and validates the input.
func (in InvestmentInput) Clean() (InvestmentInput, error) {
	var err error
	if in.Name, err = cleanText("name", in.Name, 1, maxHoldingLen); err != nil {
		return in, err
	}
	if !oneOf(in.Type, InvestmentTypes) {
		return in, invalid("type must be one of: %s", strings.Join(InvestmentTypes, ", "))
	}
	if err = cleanAmount(in.AmountMinor); err != nil {
		return in, err
	}
	if v := in.CurrentValueMinor; v != nil && (*v < 0 || *v > maxMinor) {
		return in, invalid("current_value_minor must be between 0 and %d", int64(maxMinor))
	}
	if err = cleanDate("invested_on", in.InvestedOn); err != nil {
		return in, err
	}
	in.Note, err = cleanText("note", in.Note, 0, maxNoteLen)
	return in, err
}

// ---------------------------------------------------------------------------
// Savings
// ---------------------------------------------------------------------------

// Saving is money set aside, optionally into one account.
type Saving struct {
	ID          int64   `json:"id"`
	AccountID   *int64  `json:"account_id"`
	AccountName *string `json:"account_name"`
	AmountMinor int64   `json:"amount_minor"`
	SavedOn     string  `json:"saved_on"`
	Note        string  `json:"note"`
}

// SavingInput is the body of POST/PUT /fintrack/savings.
type SavingInput struct {
	AccountID   *int64 `json:"account_id"`
	AmountMinor int64  `json:"amount_minor"`
	SavedOn     string `json:"saved_on"`
	Note        string `json:"note"`
}

// Clean trims and validates the input.
func (in SavingInput) Clean() (SavingInput, error) {
	if err := cleanID("account_id", in.AccountID); err != nil {
		return in, err
	}
	if err := cleanAmount(in.AmountMinor); err != nil {
		return in, err
	}
	if err := cleanDate("saved_on", in.SavedOn); err != nil {
		return in, err
	}
	var err error
	in.Note, err = cleanText("note", in.Note, 0, maxNoteLen)
	return in, err
}

// ---------------------------------------------------------------------------
// Lists
// ---------------------------------------------------------------------------

// Paging defaults for list endpoints.
const (
	defaultLimit = 50
	maxLimit     = 200
)

// ListFilter holds the optional query parameters of the list endpoints. Each
// list uses the fields that make sense for it and ignores the rest. From and To
// are inclusive YYYY-MM-DD dates ("" means no limit).
type ListFilter struct {
	From, To   string
	CategoryID *int64 // expenses
	AccountID  *int64 // savings
	Kind       string // income: earned | other
	Type       string // investments
	Limit      int
	Offset     int
}

// ---------------------------------------------------------------------------
// Summary
// ---------------------------------------------------------------------------

// SummaryQuery says what period the dashboard covers. From and To are
// inclusive dates; both empty means "all time". Today is the owner's current
// date (the browser sends it), used for the monthly average.
type SummaryQuery struct {
	From, To, Today string
}

// CategoryTotal is how much was spent in one category in the period.
// CategoryID is nil for expenses without a category.
type CategoryTotal struct {
	CategoryID *int64  `json:"category_id"`
	Name       string  `json:"name"`
	Color      *string `json:"color"`
	TotalMinor int64   `json:"total_minor"`
}

// Summary is everything the FinTrack dashboard shows.
type Summary struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Today string `json:"today"`

	IncomeEarnedMinor int64 `json:"income_earned_minor"`
	IncomeOtherMinor  int64 `json:"income_other_minor"`
	IncomeMinor       int64 `json:"income_minor"` // earned + other: all money in
	ExpenseMinor      int64 `json:"expense_minor"`
	InvestmentMinor   int64 `json:"investment_minor"`
	SavingMinor       int64 `json:"saving_minor"`
	// UnallocatedMinor is money in minus expenses, investments and savings.
	// Negative means more went out than came in during the period.
	UnallocatedMinor int64 `json:"unallocated_minor"`

	// AvgMonthlyExpenseMinor is a rough monthly spend over the last 12 months
	// (or fewer, if the first expense is more recent). It ignores the period.
	AvgMonthlyExpenseMinor int64 `json:"avg_monthly_expense_minor"`
	// InvestmentValueMinor is the latest value of all holdings: the entered
	// current value where there is one, otherwise the amount invested. It
	// ignores the period.
	InvestmentValueMinor int64 `json:"investment_value_minor"`
	// BankTotalMinor is the sum of every account balance. It ignores the period.
	BankTotalMinor int64 `json:"bank_total_minor"`

	ExpenseByCategory []CategoryTotal `json:"expense_by_category"`
	Accounts          []Account       `json:"accounts"`
}

// Finish fills the derived fields once the stored totals are set.
func (s *Summary) Finish() {
	s.IncomeMinor = s.IncomeEarnedMinor + s.IncomeOtherMinor
	s.UnallocatedMinor = s.IncomeMinor - s.ExpenseMinor - s.InvestmentMinor - s.SavingMinor
}

// averageWindowMonths is how far back the monthly average looks.
const averageWindowMonths = 12

// AverageWindowStart is the first day of the earliest month the monthly
// average may use: 11 months before the current one, so the window is the
// current month plus the 11 before it.
func AverageWindowStart(today time.Time) time.Time {
	return time.Date(today.Year(), today.Month()-(averageWindowMonths-1), 1, 0, 0, 0, 0, time.UTC)
}

// AverageMonthly estimates monthly spending. windowTotal is everything spent
// since AverageWindowStart(today); first is the date of the very first expense.
// The total is divided by the number of calendar months from the first expense
// (or the window start, whichever is later) up to and including this month, so
// a new user is not averaged over months before they started tracking. The
// result is rounded to the nearest minor unit.
func AverageMonthly(windowTotal int64, first, today time.Time) int64 {
	start := AverageWindowStart(today)
	if first.After(start) {
		start = time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
	months := int64((today.Year()-start.Year())*12 + int(today.Month()-start.Month()) + 1)
	if months < 1 {
		months = 1
	}
	return (windowTotal + months/2) / months
}
