// Package fintrack implements the FinTrack backend: accounts whose balances
// are computed from linked income, expenses, investments, savings and
// transfers; holdings with buy/sell transactions; budgets; recurring rules; and
// a dashboard summary (net worth, savings rate, trend) built from them.
//
// File map:
//
//	model.go     data types, allowed values, input validation and summary maths
//	store.go     Store and Repo interfaces (what the handlers need from a database)
//	postgres.go  Store implementation backed by PostgreSQL (records)
//	summary.go   dashboard summary and recurring rules (PostgreSQL)
//	handler.go   HTTP handlers and route registration
//	json.go      small JSON request/response helpers
//
// Money is always a whole number of minor units (paise for INR) named
// *_minor, so nothing is ever rounded by floating point. Dates are
// "YYYY-MM-DD" strings: the calendar day the money moved.
//
// How the pieces connect:
//
//   - An account's balance = opening balance + income, refunds and returns
//     received - expenses + sells - buys + savings and transfers in - those out.
//     Credit cards and loans are accounts whose balance is negative while money
//     is owed. Any account may be overdrawn.
//   - Savings are transfers into an account of kind "savings". A loan received
//     is a transfer out of a loan account; a card payment is a transfer into the
//     card account. Neither is income.
//   - Refunds (also reimbursements and cashback) reduce spending in their
//     category instead of counting as income. Returns (interest, dividends,
//     rent) belong to a holding. Selling is a "sell" transaction on a holding.
package fintrack

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Limits. They mirror the CHECK constraints in migrations 0004 and 0005.
const (
	maxMinor      = 10_000_000_000_000 // 100 billion rupees; far below int64 and JS safe integers
	maxNoteLen    = 500
	maxNameLen    = 50 // category and income source
	maxAccountLen = 80
	maxHoldingLen = 100
	maxRuleLen    = 80
	maxRateBP     = 10_000 // 100.00 %

	minYear = 2000
	maxYear = 2100
)

const dateLayout = "2006-01-02"

var colorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// Allowed values. They are also what the frontend offers in its dropdowns.
var (
	// IncomeKinds: earned (salary...), other (gifts...), return (interest,
	// dividends, rent from a holding) and refund (reduces an expense).
	IncomeKinds = []string{"earned", "other", "return", "refund"}
	// SourceKinds are the kinds an income source can belong to.
	SourceKinds     = []string{"earned", "other"}
	AccountKinds    = []string{"bank", "savings", "cash", "wallet", "credit_card", "loan", "other"}
	InvestmentTypes = []string{"stocks", "mutual_fund", "fixed_deposit", "gold", "crypto", "real_estate", "retirement", "other"}
	TxnKinds        = []string{"buy", "sell"}
	RuleKinds       = []string{"expense", "income", "investment"}
	Frequencies     = []string{"weekly", "monthly", "yearly"}
)

func oneOf(v string, list []string) bool {
	for _, x := range list {
		if v == x {
			return true
		}
	}
	return false
}

// IsLiability reports whether an account kind holds money owed (credit card, loan).
func IsLiability(kind string) bool { return kind == "credit_card" || kind == "loan" }

// ValidationError is returned for bad client input; handlers turn it into HTTP 400.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, args ...any) error {
	return &ValidationError{Msg: fmt.Sprintf(format, args...)}
}

// Errors a Store returns for the matching situations; anything else is a server error.
var (
	ErrNotFound         = errors.New("not found")
	ErrDuplicateName    = errors.New("that name (or that category) is already used")
	ErrUnknownReference = errors.New("a category, account, source or holding you chose does not exist")
	ErrInUse            = errors.New("it is still used by other records: move or remove them first")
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

func requireID(field string, id *int64, why string) error {
	if id == nil {
		return invalid("%s is required%s", field, why)
	}
	return cleanID(field, id)
}

func forbidID(field string, id *int64, why string) error {
	if id != nil {
		return invalid("%s is not used %s", field, why)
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
// Income sources
// ---------------------------------------------------------------------------

// IncomeSource is a managed name for where income comes from ("Salary"), so
// the same source is never split by spelling.
type IncomeSource struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"` // earned | other
}

// IncomeSourceInput is the body of POST/PUT /fintrack/income-sources.
type IncomeSourceInput struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// Clean trims and validates the input.
func (in IncomeSourceInput) Clean() (IncomeSourceInput, error) {
	name, err := cleanText("name", in.Name, 1, maxNameLen)
	if err != nil {
		return in, err
	}
	in.Name = name
	if !oneOf(in.Kind, SourceKinds) {
		return in, invalid("kind must be one of: %s", strings.Join(SourceKinds, ", "))
	}
	return in, nil
}

// ---------------------------------------------------------------------------
// Accounts
// ---------------------------------------------------------------------------

// Account is a bank account, cash pile, wallet, credit card or loan.
//
// BalanceMinor is computed from the account's linked entries and is negative
// when money is owed (or the account is overdrawn). OpeningBalanceMinor is what
// the owner typed: for a credit card or loan it is the amount owed (positive).
type Account struct {
	ID                  int64     `json:"id"`
	Name                string    `json:"name"`
	Kind                string    `json:"kind"`
	Liability           bool      `json:"liability"`
	OpeningBalanceMinor int64     `json:"opening_balance_minor"`
	BalanceMinor        int64     `json:"balance_minor"`
	UpdatedAt           time.Time `json:"updated_at"`
	// LastCheckedOn and LastDriftMinor describe the last time the owner compared
	// the account with the real balance: drift = real - expected (for a
	// liability, owed - expected owed). Zero drift means the books matched.
	LastCheckedOn  *string `json:"last_checked_on"`
	LastDriftMinor *int64  `json:"last_drift_minor"`
}

// AccountInput is the body of POST/PUT /fintrack/accounts.
type AccountInput struct {
	Name                string `json:"name"`
	Kind                string `json:"kind"`
	OpeningBalanceMinor int64  `json:"opening_balance_minor"`
}

// Clean trims and validates the input. For credit cards and loans the opening
// balance is the amount owed, so it cannot be negative; other accounts may
// start overdrawn.
func (in AccountInput) Clean() (AccountInput, error) {
	name, err := cleanText("name", in.Name, 1, maxAccountLen)
	if err != nil {
		return in, err
	}
	in.Name = name
	if !oneOf(in.Kind, AccountKinds) {
		return in, invalid("kind must be one of: %s", strings.Join(AccountKinds, ", "))
	}
	lo := int64(-maxMinor)
	if IsLiability(in.Kind) {
		lo = 0
	}
	if in.OpeningBalanceMinor < lo || in.OpeningBalanceMinor > maxMinor {
		return in, invalid("opening_balance_minor must be between %d and %d", lo, int64(maxMinor))
	}
	return in, nil
}

// ReconcileInput is the body of POST /fintrack/accounts/{id}/reconcile: the
// balance the bank (or card statement) really shows right now. For a credit
// card or loan, send the amount owed.
type ReconcileInput struct {
	BalanceMinor int64  `json:"balance_minor"`
	CheckedOn    string `json:"checked_on"`
}

// Clean validates the input.
func (in ReconcileInput) Clean() (ReconcileInput, error) {
	if in.BalanceMinor < -maxMinor || in.BalanceMinor > maxMinor {
		return in, invalid("balance_minor must be between %d and %d", int64(-maxMinor), int64(maxMinor))
	}
	return in, cleanDate("checked_on", in.CheckedOn)
}

// Reconciliation is what POST /fintrack/accounts/{id}/reconcile returns. The
// account's opening balance is moved by DriftMinor so its balance now matches
// what was entered, and the check is kept as history.
type Reconciliation struct {
	Account       Account `json:"account"`
	ExpectedMinor int64   `json:"expected_minor"`
	EnteredMinor  int64   `json:"entered_minor"`
	DriftMinor    int64   `json:"drift_minor"`
}

// ---------------------------------------------------------------------------
// Income (earned, other, returns, refunds)
// ---------------------------------------------------------------------------

// Income is one amount of money received.
type Income struct {
	ID           int64   `json:"id"`
	Kind         string  `json:"kind"`
	SourceID     *int64  `json:"source_id"`
	SourceName   *string `json:"source_name"`
	AmountMinor  int64   `json:"amount_minor"`
	ReceivedOn   string  `json:"received_on"`
	AccountID    *int64  `json:"account_id"`
	AccountName  *string `json:"account_name"`
	HoldingID    *int64  `json:"holding_id"`
	HoldingName  *string `json:"holding_name"`
	CategoryID   *int64  `json:"category_id"`
	CategoryName *string `json:"category_name"`
	Note         string  `json:"note"`
}

// IncomeInput is the body of POST/PUT /fintrack/income.
//
//	earned, other  need source_id (of the same kind)
//	return         needs holding_id (the holding that paid it)
//	refund         needs category_id (the spending it reduces)
//
// account_id (where the money landed) is optional for all of them.
type IncomeInput struct {
	Kind        string `json:"kind"`
	SourceID    *int64 `json:"source_id"`
	AmountMinor int64  `json:"amount_minor"`
	ReceivedOn  string `json:"received_on"`
	AccountID   *int64 `json:"account_id"`
	HoldingID   *int64 `json:"holding_id"`
	CategoryID  *int64 `json:"category_id"`
	Note        string `json:"note"`
}

// Clean trims and validates the input.
func (in IncomeInput) Clean() (IncomeInput, error) {
	if !oneOf(in.Kind, IncomeKinds) {
		return in, invalid("kind must be one of: %s", strings.Join(IncomeKinds, ", "))
	}
	for field, id := range map[string]*int64{"source_id": in.SourceID, "account_id": in.AccountID, "holding_id": in.HoldingID, "category_id": in.CategoryID} {
		if err := cleanID(field, id); err != nil {
			return in, err
		}
	}
	var err error
	switch in.Kind {
	case "earned", "other":
		if err = requireID("source_id", in.SourceID, " (pick where the money came from)"); err == nil {
			err = firstErr(forbidID("holding_id", in.HoldingID, "for this kind"), forbidID("category_id", in.CategoryID, "for this kind"))
		}
	case "return":
		if err = requireID("holding_id", in.HoldingID, " (pick the investment that paid it)"); err == nil {
			err = firstErr(forbidID("source_id", in.SourceID, "for a return"), forbidID("category_id", in.CategoryID, "for a return"))
		}
	case "refund":
		if err = requireID("category_id", in.CategoryID, " (pick the spending it reduces)"); err == nil {
			err = firstErr(forbidID("source_id", in.SourceID, "for a refund"), forbidID("holding_id", in.HoldingID, "for a refund"))
		}
	}
	if err != nil {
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

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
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
	AccountID     *int64  `json:"account_id"`
	AccountName   *string `json:"account_name"`
	AmountMinor   int64   `json:"amount_minor"`
	SpentOn       string  `json:"spent_on"`
	Note          string  `json:"note"`
}

// ExpenseInput is the body of POST/PUT /fintrack/expenses. A category is
// required so nothing lands in a grey "uncategorized" slice; expenses saved
// before that rule may still have none until they are edited.
type ExpenseInput struct {
	CategoryID  *int64 `json:"category_id"`
	AccountID   *int64 `json:"account_id"`
	AmountMinor int64  `json:"amount_minor"`
	SpentOn     string `json:"spent_on"`
	Note        string `json:"note"`
}

// Clean trims and validates the input.
func (in ExpenseInput) Clean() (ExpenseInput, error) {
	if err := requireID("category_id", in.CategoryID, " (pick a category)"); err != nil {
		return in, err
	}
	if err := cleanID("account_id", in.AccountID); err != nil {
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
// Holdings and their transactions
// ---------------------------------------------------------------------------

// Holding is one thing you own (a fund, a stock, an FD, gold...). Its buys and
// sells are Investment records; its current value is kept here, once.
//
// The money fields are totals over the holding's whole life: BoughtMinor and
// SoldMinor from its transactions, ReturnsMinor from income of kind "return".
// ValueMinor is the current value if one was entered, otherwise what is still
// invested (bought - sold). GainMinor = value + sold + returns - bought.
type Holding struct {
	ID                int64   `json:"id"`
	Name              string  `json:"name"`
	Type              string  `json:"type"`
	CurrentValueMinor *int64  `json:"current_value_minor"`
	ValueUpdatedOn    *string `json:"value_updated_on"`
	InterestRateBP    *int    `json:"interest_rate_bp"`
	MaturityDate      *string `json:"maturity_date"`
	Note              string  `json:"note"`
	BoughtMinor       int64   `json:"bought_minor"`
	SoldMinor         int64   `json:"sold_minor"`
	ReturnsMinor      int64   `json:"returns_minor"`
	ValueMinor        int64   `json:"value_minor"`
	GainMinor         int64   `json:"gain_minor"`
}

// HoldingInput is the body of POST/PUT /fintrack/holdings. interest_rate_bp is
// the yearly rate in basis points (7.25 % = 725).
type HoldingInput struct {
	Name              string  `json:"name"`
	Type              string  `json:"type"`
	CurrentValueMinor *int64  `json:"current_value_minor"`
	InterestRateBP    *int    `json:"interest_rate_bp"`
	MaturityDate      *string `json:"maturity_date"`
	Note              string  `json:"note"`
}

// Clean trims and validates the input.
func (in HoldingInput) Clean() (HoldingInput, error) {
	var err error
	if in.Name, err = cleanText("name", in.Name, 1, maxHoldingLen); err != nil {
		return in, err
	}
	if !oneOf(in.Type, InvestmentTypes) {
		return in, invalid("type must be one of: %s", strings.Join(InvestmentTypes, ", "))
	}
	if v := in.CurrentValueMinor; v != nil && (*v < 0 || *v > maxMinor) {
		return in, invalid("current_value_minor must be between 0 and %d", int64(maxMinor))
	}
	if v := in.InterestRateBP; v != nil && (*v < 0 || *v > maxRateBP) {
		return in, invalid("interest_rate_bp must be between 0 and %d", maxRateBP)
	}
	if in.MaturityDate != nil {
		if *in.MaturityDate == "" {
			in.MaturityDate = nil
		} else if err = cleanDate("maturity_date", *in.MaturityDate); err != nil {
			return in, err
		}
	}
	in.Note, err = cleanText("note", in.Note, 0, maxNoteLen)
	return in, err
}

// Investment is one buy or sell of a holding.
type Investment struct {
	ID          int64   `json:"id"`
	HoldingID   int64   `json:"holding_id"`
	HoldingName string  `json:"holding_name"`
	HoldingType string  `json:"holding_type"`
	Kind        string  `json:"kind"` // buy | sell
	AccountID   *int64  `json:"account_id"`
	AccountName *string `json:"account_name"`
	AmountMinor int64   `json:"amount_minor"`
	TxnOn       string  `json:"txn_on"`
	Note        string  `json:"note"`
}

// InvestmentInput is the body of POST/PUT /fintrack/investments. account_id is
// the account the money left (buy) or arrived in (sell).
type InvestmentInput struct {
	HoldingID   *int64 `json:"holding_id"`
	Kind        string `json:"kind"`
	AccountID   *int64 `json:"account_id"`
	AmountMinor int64  `json:"amount_minor"`
	TxnOn       string `json:"txn_on"`
	Note        string `json:"note"`
}

// Clean trims and validates the input.
func (in InvestmentInput) Clean() (InvestmentInput, error) {
	if err := requireID("holding_id", in.HoldingID, " (pick the investment, or add it first)"); err != nil {
		return in, err
	}
	if !oneOf(in.Kind, TxnKinds) {
		return in, invalid("kind must be one of: %s", strings.Join(TxnKinds, ", "))
	}
	if err := cleanID("account_id", in.AccountID); err != nil {
		return in, err
	}
	if err := cleanAmount(in.AmountMinor); err != nil {
		return in, err
	}
	if err := cleanDate("txn_on", in.TxnOn); err != nil {
		return in, err
	}
	var err error
	in.Note, err = cleanText("note", in.Note, 0, maxNoteLen)
	return in, err
}

// ---------------------------------------------------------------------------
// Savings (a transfer into a savings account)
// ---------------------------------------------------------------------------

// Saving is money moved into a savings account, optionally out of another
// account. Because it moves balances, nothing is typed twice.
type Saving struct {
	ID              int64   `json:"id"`
	AccountID       *int64  `json:"account_id"` // the savings account it went into
	AccountName     *string `json:"account_name"`
	FromAccountID   *int64  `json:"from_account_id"`
	FromAccountName *string `json:"from_account_name"`
	AmountMinor     int64   `json:"amount_minor"`
	SavedOn         string  `json:"saved_on"`
	Note            string  `json:"note"`
}

// SavingInput is the body of POST/PUT /fintrack/savings. account_id must be an
// account of kind "savings".
type SavingInput struct {
	AccountID     *int64 `json:"account_id"`
	FromAccountID *int64 `json:"from_account_id"`
	AmountMinor   int64  `json:"amount_minor"`
	SavedOn       string `json:"saved_on"`
	Note          string `json:"note"`
}

// Clean trims and validates the input.
func (in SavingInput) Clean() (SavingInput, error) {
	if err := requireID("account_id", in.AccountID, " (the savings account)"); err != nil {
		return in, err
	}
	if err := cleanID("from_account_id", in.FromAccountID); err != nil {
		return in, err
	}
	if in.FromAccountID != nil && *in.FromAccountID == *in.AccountID {
		return in, invalid("from_account_id and account_id must be different accounts")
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
// Transfers
// ---------------------------------------------------------------------------

// Transfer is money moved between two of your accounts: bank to wallet, an ATM
// withdrawal (bank to cash), a card payment (bank to card), a loan received
// (loan to bank) or repaid (bank to loan). It is neither income nor expense.
type Transfer struct {
	ID              int64  `json:"id"`
	FromAccountID   int64  `json:"from_account_id"`
	FromAccountName string `json:"from_account_name"`
	ToAccountID     int64  `json:"to_account_id"`
	ToAccountName   string `json:"to_account_name"`
	AmountMinor     int64  `json:"amount_minor"`
	TransferredOn   string `json:"transferred_on"`
	Note            string `json:"note"`
}

// TransferInput is the body of POST/PUT /fintrack/transfers.
type TransferInput struct {
	FromAccountID *int64 `json:"from_account_id"`
	ToAccountID   *int64 `json:"to_account_id"`
	AmountMinor   int64  `json:"amount_minor"`
	TransferredOn string `json:"transferred_on"`
	Note          string `json:"note"`
}

// Clean trims and validates the input.
func (in TransferInput) Clean() (TransferInput, error) {
	if err := requireID("from_account_id", in.FromAccountID, ""); err != nil {
		return in, err
	}
	if err := requireID("to_account_id", in.ToAccountID, ""); err != nil {
		return in, err
	}
	if *in.FromAccountID == *in.ToAccountID {
		return in, invalid("from_account_id and to_account_id must be different accounts")
	}
	if err := cleanAmount(in.AmountMinor); err != nil {
		return in, err
	}
	if err := cleanDate("transferred_on", in.TransferredOn); err != nil {
		return in, err
	}
	var err error
	in.Note, err = cleanText("note", in.Note, 0, maxNoteLen)
	return in, err
}

// ---------------------------------------------------------------------------
// Budgets
// ---------------------------------------------------------------------------

// Budget is the most you plan to spend in one category per month.
type Budget struct {
	ID            int64   `json:"id"`
	CategoryID    int64   `json:"category_id"`
	CategoryName  string  `json:"category_name"`
	CategoryColor *string `json:"category_color"`
	AmountMinor   int64   `json:"amount_minor"`
}

// BudgetInput is the body of POST/PUT /fintrack/budgets.
type BudgetInput struct {
	CategoryID  *int64 `json:"category_id"`
	AmountMinor int64  `json:"amount_minor"`
}

// Clean validates the input.
func (in BudgetInput) Clean() (BudgetInput, error) {
	if err := requireID("category_id", in.CategoryID, ""); err != nil {
		return in, err
	}
	return in, cleanAmount(in.AmountMinor)
}

// ---------------------------------------------------------------------------
// Recurring rules
// ---------------------------------------------------------------------------

// Recurring is something that repeats: rent, a subscription, a SIP, a salary.
// Each due date becomes a real entry when the rules are run (the dashboard runs
// them on load), so a missed month is caught up, not lost.
type Recurring struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Kind         string  `json:"kind"`
	AmountMinor  int64   `json:"amount_minor"`
	Frequency    string  `json:"frequency"`
	NextDueOn    string  `json:"next_due_on"`
	Active       bool    `json:"active"`
	AccountID    *int64  `json:"account_id"`
	AccountName  *string `json:"account_name"`
	CategoryID   *int64  `json:"category_id"`
	CategoryName *string `json:"category_name"`
	SourceID     *int64  `json:"source_id"`
	SourceName   *string `json:"source_name"`
	HoldingID    *int64  `json:"holding_id"`
	HoldingName  *string `json:"holding_name"`
}

// RecurringInput is the body of POST/PUT /fintrack/recurring.
//
//	expense      needs category_id
//	income       needs source_id
//	investment   needs holding_id (a buy, e.g. a monthly SIP)
type RecurringInput struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	AmountMinor int64  `json:"amount_minor"`
	Frequency   string `json:"frequency"`
	NextDueOn   string `json:"next_due_on"`
	Active      bool   `json:"active"`
	AccountID   *int64 `json:"account_id"`
	CategoryID  *int64 `json:"category_id"`
	SourceID    *int64 `json:"source_id"`
	HoldingID   *int64 `json:"holding_id"`
}

// Clean trims and validates the input.
func (in RecurringInput) Clean() (RecurringInput, error) {
	var err error
	if in.Name, err = cleanText("name", in.Name, 1, maxRuleLen); err != nil {
		return in, err
	}
	if !oneOf(in.Kind, RuleKinds) {
		return in, invalid("kind must be one of: %s", strings.Join(RuleKinds, ", "))
	}
	if !oneOf(in.Frequency, Frequencies) {
		return in, invalid("frequency must be one of: %s", strings.Join(Frequencies, ", "))
	}
	if err = cleanAmount(in.AmountMinor); err != nil {
		return in, err
	}
	if err = cleanDate("next_due_on", in.NextDueOn); err != nil {
		return in, err
	}
	for field, id := range map[string]*int64{"account_id": in.AccountID, "category_id": in.CategoryID, "source_id": in.SourceID, "holding_id": in.HoldingID} {
		if err = cleanID(field, id); err != nil {
			return in, err
		}
	}
	switch in.Kind {
	case "expense":
		err = firstErr(requireID("category_id", in.CategoryID, " for an expense"), forbidID("source_id", in.SourceID, "for an expense"), forbidID("holding_id", in.HoldingID, "for an expense"))
	case "income":
		err = firstErr(requireID("source_id", in.SourceID, " for income"), forbidID("category_id", in.CategoryID, "for income"), forbidID("holding_id", in.HoldingID, "for income"))
	case "investment":
		err = firstErr(requireID("holding_id", in.HoldingID, " for an investment"), forbidID("category_id", in.CategoryID, "for an investment"), forbidID("source_id", in.SourceID, "for an investment"))
	}
	return in, err
}

// NextDue is the date after d for a rule that repeats at frequency. Monthly
// and yearly rules keep to anchorDay (the day of the month they started on),
// using the month's last day when it is shorter: a rule anchored on the 31st
// runs on Feb 28 and then goes back to Mar 31.
func NextDue(d time.Time, frequency string, anchorDay int) time.Time {
	switch frequency {
	case "weekly":
		return d.AddDate(0, 0, 7)
	case "yearly":
		return clampedDate(d.Year()+1, d.Month(), anchorDay)
	default:
		return clampedDate(d.Year(), d.Month()+1, anchorDay)
	}
}

func clampedDate(year int, month time.Month, day int) time.Time {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC) // normalises month 13 etc.
	last := time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > last {
		day = last
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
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
	CategoryID *int64 // expenses, refunds
	AccountID  *int64 // anything linked to an account (either side of a transfer or saving)
	HoldingID  *int64 // investment transactions, returns
	Kind       string // income: earned|other|return|refund; investments: buy|sell; sources: earned|other; recurring
	Type       string // holdings
	Limit      int
	Offset     int
}

// ---------------------------------------------------------------------------
// Summary
// ---------------------------------------------------------------------------

// SummaryQuery says what period the dashboard covers. From and To are
// inclusive dates; both empty means "all time". Today is the owner's current
// date (the browser sends it), used for the monthly average, budgets and the
// trend.
type SummaryQuery struct {
	From, To, Today string
}

// CategoryTotal is how much was spent in one category in the period, after
// refunds. CategoryID is nil for expenses without a category.
type CategoryTotal struct {
	CategoryID *int64  `json:"category_id"`
	Name       string  `json:"name"`
	Color      *string `json:"color"`
	TotalMinor int64   `json:"total_minor"`
}

// BudgetStatus is one category budget against this month's spending.
type BudgetStatus struct {
	CategoryID     int64   `json:"category_id"`
	Name           string  `json:"name"`
	Color          *string `json:"color"`
	BudgetMinor    int64   `json:"budget_minor"`
	SpentMinor     int64   `json:"spent_minor"`
	RemainingMinor int64   `json:"remaining_minor"` // negative when over budget
}

// MonthPoint is one month of the trend: money in, spending (after refunds) and
// the savings rate (nil when nothing came in).
type MonthPoint struct {
	Month         string `json:"month"` // YYYY-MM
	IncomeMinor   int64  `json:"income_minor"`
	ExpenseMinor  int64  `json:"expense_minor"`
	SavingsRateBP *int64 `json:"savings_rate_bp"`
}

// Summary is everything the FinTrack dashboard shows.
//
// Flow numbers (income, expense, investment, saving...) cover the period. The
// "as of now" numbers (accounts, net worth, holdings, budgets, trend, monthly
// average) ignore the period.
type Summary struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Today string `json:"today"`

	// Money in. Refunds are not income: they reduce spending.
	IncomeEarnedMinor int64 `json:"income_earned_minor"`
	IncomeOtherMinor  int64 `json:"income_other_minor"`
	IncomeReturnMinor int64 `json:"income_return_minor"` // interest, dividends, rent
	IncomeMinor       int64 `json:"income_minor"`        // earned + other + returns
	RefundMinor       int64 `json:"refund_minor"`

	// Money out.
	ExpenseGrossMinor   int64 `json:"expense_gross_minor"`
	ExpenseMinor        int64 `json:"expense_minor"` // gross - refunds
	InvestmentBuyMinor  int64 `json:"investment_buy_minor"`
	InvestmentSellMinor int64 `json:"investment_sell_minor"`
	InvestmentMinor     int64 `json:"investment_minor"` // buys - sells (negative: net money taken out)
	SavingMinor         int64 `json:"saving_minor"`

	// UnallocatedMinor is money in minus spending, net investing and savings.
	// Negative means the period was paid for from money you already had
	// (balances, savings, sold holdings); FromExistingMinor is that amount.
	UnallocatedMinor  int64 `json:"unallocated_minor"`
	FromExistingMinor int64 `json:"from_existing_minor"`
	// SavingsRateBP is (income - spending) / income in basis points, or nil
	// when no income came in during the period.
	SavingsRateBP *int64 `json:"savings_rate_bp"`

	// AvgMonthlyExpenseMinor is the average monthly spend over completed months
	// of the last 12 (AvgMonths of them). With no completed month yet it is the
	// current month so far and AvgPartial is true.
	AvgMonthlyExpenseMinor int64 `json:"avg_monthly_expense_minor"`
	AvgMonths              int   `json:"avg_months"`
	AvgPartial             bool  `json:"avg_partial"`

	// Net worth = assets (accounts above zero) + holdings - liabilities
	// (accounts below zero: cards, loans, overdrafts).
	AssetsMinor      int64 `json:"assets_minor"`
	LiabilitiesMinor int64 `json:"liabilities_minor"`
	// BankTotalMinor is the sum of every account balance (assets - liabilities).
	BankTotalMinor int64 `json:"bank_total_minor"`
	NetWorthMinor  int64 `json:"net_worth_minor"`

	// Holdings, all time.
	InvestmentValueMinor   int64 `json:"investment_value_minor"`
	InvestmentCostMinor    int64 `json:"investment_cost_minor"` // bought - sold
	InvestmentReturnsMinor int64 `json:"investment_returns_minor"`
	InvestmentGainMinor    int64 `json:"investment_gain_minor"` // value + sold + returns - bought

	ExpenseByCategory []CategoryTotal `json:"expense_by_category"`
	Accounts          []Account       `json:"accounts"`
	Budgets           []BudgetStatus  `json:"budgets"`
	Trend             []MonthPoint    `json:"trend"`
}

// Finish fills the derived fields once the stored totals are set.
func (s *Summary) Finish() {
	s.IncomeMinor = s.IncomeEarnedMinor + s.IncomeOtherMinor + s.IncomeReturnMinor
	s.ExpenseMinor = s.ExpenseGrossMinor - s.RefundMinor
	s.InvestmentMinor = s.InvestmentBuyMinor - s.InvestmentSellMinor
	s.UnallocatedMinor = s.IncomeMinor - s.ExpenseMinor - s.InvestmentMinor - s.SavingMinor
	s.FromExistingMinor = 0
	if s.UnallocatedMinor < 0 {
		s.FromExistingMinor = -s.UnallocatedMinor
	}
	s.SavingsRateBP = SavingsRate(s.IncomeMinor, s.ExpenseMinor)
}

// SavingsRate is (income - spending) / income in basis points (2500 = 25 %),
// rounded toward zero; nil when income is zero. It is negative when spending
// was higher than income.
func SavingsRate(income, spending int64) *int64 {
	if income <= 0 {
		return nil
	}
	v := (income - spending) * 10000 / income
	return &v
}

// FinishAccounts totals the account balances and the holdings into net worth.
func (s *Summary) FinishAccounts() {
	s.AssetsMinor, s.LiabilitiesMinor, s.BankTotalMinor = 0, 0, 0
	for _, a := range s.Accounts {
		s.BankTotalMinor += a.BalanceMinor
		if a.BalanceMinor >= 0 {
			s.AssetsMinor += a.BalanceMinor
		} else {
			s.LiabilitiesMinor += -a.BalanceMinor
		}
	}
	s.NetWorthMinor = s.AssetsMinor + s.InvestmentValueMinor - s.LiabilitiesMinor
}

// averageWindowMonths is how far back the monthly average looks.
const averageWindowMonths = 12

// MonthStart is the first day of t's month, in UTC.
func MonthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// AverageWindowStart is the first day of the earliest month the monthly
// average may use: 12 months before the current one. The window is the 12
// completed months before the current month.
func AverageWindowStart(today time.Time) time.Time {
	return time.Date(today.Year(), today.Month()-averageWindowMonths, 1, 0, 0, 0, 0, time.UTC)
}

// AverageMonthly estimates monthly spending from completed months only, so the
// current partial month does not drag the average down early in the month.
// completedTotal is everything spent from AverageWindowStart(today) up to the
// end of last month; currentMonth is what has been spent so far this month;
// first is the date of the very first expense. The total is divided by the
// number of completed calendar months from the first expense (or the window
// start, whichever is later). With no completed month yet it returns the
// current month so far, months = 0 and partial = true.
func AverageMonthly(completedTotal, currentMonth int64, first, today time.Time) (avg int64, months int, partial bool) {
	thisMonth := MonthStart(today)
	start := AverageWindowStart(today)
	if first.After(start) {
		start = MonthStart(first)
	}
	months = (thisMonth.Year()-start.Year())*12 + int(thisMonth.Month()-start.Month())
	if months < 1 {
		return currentMonth, 0, true
	}
	n := int64(months)
	return (completedTotal + n/2) / n, months, false
}
