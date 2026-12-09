package chat

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DevNishantHub/SelfOps/Backend/internal/fintrack"
)

type collectionSpec struct{ name, tool, fields string }

var collections = []collectionSpec{
	{"expenses", "add_expense", "category amount spent_on account note"},
	{"income", "add_income", "kind source amount received_on account holding category note"},
	{"transfers", "add_transfer", "from_account to_account amount transferred_on note"},
	{"savings", "add_saving", "account from_account amount saved_on note"},
	{"investments", "add_investment", "holding kind account amount txn_on note"},
	{"holdings", "add_holding", "name type current_value interest_rate_bp maturity_date note"},
	{"accounts", "add_account", "name kind opening_balance"},
	{"recurring", "add_recurring", "name kind amount frequency next_due_on active account category source holding"},
	{"categories", "add_expense_category", "name color"},
	{"income-sources", "add_income_source", "name kind"},
	{"budgets", "set_budget", "category amount"},
}
var references = map[string]string{"category": "categories", "account": "accounts", "from_account": "accounts", "to_account": "accounts", "source": "income-sources", "holding": "holdings"}

func fieldSchema(k string) map[string]any {
	if references[k] != "" {
		return str("Existing " + k + " name. If two share a name, use id:<number> from list_records.")
	}
	switch k {
	case "amount", "balance", "opening_balance", "current_value":
		return map[string]any{"type": "number", "description": "Rupees, at most two decimal places"}
	case "active", "lookup_only":
		return flag(k)
	case "id", "limit", "offset", "interest_rate_bp":
		return num(k)
	case "clear_fields":
		return map[string]any{"type": "array", "items": map[string]any{"type": "string"},
			"description": "Reference fields to remove (for example holding or category). A null value never clears anything; name the field here."}
	case "collection":
		return str("Collection: expenses, income, transfers, savings, investments, holdings, accounts, recurring, categories, income-sources or budgets")
	}
	return str(k)
}
func recordDeclarations() []functionDecl {
	var out []functionDecl
	all := "collection"
	add := func(name, desc, fields string, required []string) {
		props := map[string]any{}
		for _, k := range strings.Fields(fields) {
			props[k] = fieldSchema(k)
		}
		out = append(out, functionDecl{Name: name, Description: desc, Parameters: obj(required, props)})
	}
	for _, c := range collections {
		add(c.tool, "Save "+c.name+" using existing reference names and YYYY-MM-DD dates.", c.fields, nil)
		all += " " + c.fields
	}
	add("draft_entry", "Prepare an editable entry without saving.", all, []string{"collection"})
	add("update_record", "Change only supplied fields of an existing record.", all+" id clear_fields", []string{"collection", "id"})
	add("list_records", "Find records. Set lookup_only when locating a record for another tool.", "collection category account holding kind type from to limit offset lookup_only", []string{"collection"})
	add("reconcile_account", "Prepare a reconciliation with the real account balance. For a credit card or loan give the amount owed (negative if overpaid, in credit). Nothing is saved: the user reviews a card and presses Confirm.", "account balance checked_on", []string{"account", "balance"})
	return out
}

type namedRecord struct {
	ID   int64
	Name string
}

func names[In, Out any](ctx context.Context, repo fintrack.Repo[In, Out], identify func(Out) namedRecord) ([]namedRecord, error) {
	var result []namedRecord
	for {
		rows, total, err := repo.List(ctx, fintrack.ListFilter{Offset: len(result), Limit: 200})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			result = append(result, identify(row))
		}
		if len(rows) == 0 || len(result) >= total {
			return result, nil
		}
	}
}
func (t *toolbox) options(ctx context.Context, c string) ([]namedRecord, error) {
	if rows, ok := t.refs[c]; ok {
		return rows, nil
	}
	rows, err := t.loadOptions(ctx, c)
	if err != nil {
		return nil, err
	}
	if t.refs == nil {
		t.refs = map[string][]namedRecord{}
	}
	t.refs[c] = rows
	return rows, nil
}
func (t *toolbox) loadOptions(ctx context.Context, c string) ([]namedRecord, error) {
	switch c {
	case "accounts":
		return names(ctx, t.finance.Accounts(), func(v fintrack.Account) namedRecord { return namedRecord{v.ID, v.Name} })
	case "categories":
		return names(ctx, t.finance.Categories(), func(v fintrack.Category) namedRecord { return namedRecord{v.ID, v.Name} })
	case "holdings":
		return names(ctx, t.finance.Holdings(), func(v fintrack.Holding) namedRecord { return namedRecord{v.ID, v.Name} })
	case "income-sources":
		return names(ctx, t.finance.IncomeSources(), func(v fintrack.IncomeSource) namedRecord { return namedRecord{v.ID, v.Name} })
	}
	return nil, userError("unknown reference collection")
}

// resolve turns a name (or "id:<n>") into a record id. Two records whose names
// differ only by case are ambiguous by name; the error lists their ids so the
// model can pick one with id:<n> after asking the user.
func (t *toolbox) resolve(ctx context.Context, c string, v any) (int64, error) {
	name, ok := v.(string)
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return 0, userError("expected a name for " + c)
	}
	rows, err := t.options(ctx, c)
	if err != nil {
		return 0, err
	}
	if rest, found := strings.CutPrefix(strings.ToLower(name), "id:"); found {
		n, perr := strconv.ParseInt(strings.TrimSpace(rest), 10, 64)
		for _, r := range rows {
			if perr == nil && r.ID == n {
				return n, nil
			}
		}
		return 0, userError("no " + c + " record with " + name)
	}
	var matches []string
	var id int64
	for _, r := range rows {
		if strings.EqualFold(r.Name, name) {
			id = r.ID
			matches = append(matches, r.Name+" (id:"+strconv.FormatInt(r.ID, 10)+")")
		}
	}
	switch len(matches) {
	case 0:
		return 0, userError("unknown " + c + " name: " + name)
	case 1:
		return id, nil
	}
	return 0, userError("ambiguous name: " + name + " matches " + strings.Join(matches, ", ") + ". Ask the user which one, then use id:<number>.")
}

// minor converts rupees to paise. Amounts cannot be negative; only opening
// balances and reconciliation balances may be (see signedMinor).
func minor(v any) (int64, error) { return toMinor(v, false) }

func signedMinor(v any) (int64, error) { return toMinor(v, true) }

func toMinor(v any, signed bool) (int64, error) {
	n, ok := v.(float64)
	if !ok || math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > float64(fintrack.MaxMinor)/100 || math.Round(n*100)/100 != n || (n < 0 && !signed) {
		return 0, userError("use a rupee amount with at most two decimals within the FinTrack limit (negative only for opening balances)")
	}
	return int64(math.Round(n * 100)), nil
}
func (t *toolbox) moneyRecord(ctx context.Context, tool string, args map[string]any) (map[string]any, *Action, error) {
	if t.finance == nil {
		return nil, nil, userError("unknown tool " + tool)
	}
	if tool == "reconcile_account" {
		// Reconciling rewrites an account's opening balance, so chat never does
		// it on its own: it prepares a preview and the user confirms in the card.
		id, err := t.resolve(ctx, "accounts", args["account"])
		if err != nil {
			return nil, nil, err
		}
		balance, err := signedMinor(args["balance"])
		if err != nil {
			return nil, nil, err
		}
		day, _ := args["checked_on"].(string)
		if day == "" {
			day = t.now().In(t.loc).Format(time.DateOnly)
		}
		in, err := (fintrack.ReconcileInput{BalanceMinor: balance, CheckedOn: day}).Clean()
		if err != nil {
			return nil, nil, err
		}
		acc, err := t.finance.Accounts().Get(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		return map[string]any{
			"collection": "accounts", "account": acc, "entered_minor": in.BalanceMinor, "checked_on": in.CheckedOn,
			"status":      "not_saved",
			"instruction": "Nothing was changed. Tell the user to review the card and press Confirm to apply this reconciliation.",
		}, nil, nil
	}
	var c collectionSpec
	for _, x := range collections {
		if tool == x.tool || ((tool == "list_records" || tool == "update_record" || tool == "draft_entry") && args["collection"] == x.name) {
			c = x
			break
		}
	}
	if c.name == "" {
		return nil, nil, userError("unknown tool or collection")
	}
	if tool == "list_records" {
		supported := map[string]string{"expenses": "from to category account", "income": "from to kind category account holding", "investments": "from to kind account holding", "savings": "from to account", "transfers": "from to account", "holdings": "type", "budgets": "category", "recurring": "kind", "income-sources": "kind"}
		allowed := strings.Fields("collection limit offset lookup_only " + supported[c.name])
		for key := range args {
			if !slices.Contains(allowed, key) {
				return nil, nil, userError(key + " filter is unavailable for " + c.name)
			}
		}
		c.fields = supported[c.name]
	}
	fields := map[string]any{}
	for _, k := range strings.Fields(c.fields) {
		v, ok := args[k]
		if !ok {
			continue
		}
		key := k
		if ref := references[k]; ref != "" {
			key += "_id"
			if v == nil {
				continue // null never clears a link; update_record uses clear_fields
			}
			id, err := t.resolve(ctx, ref, v)
			if err != nil {
				return nil, nil, err
			}
			v = id
		}
		if k == "amount" || k == "opening_balance" || k == "current_value" {
			key += "_minor"
			if v != nil {
				n, err := toMinor(v, k == "opening_balance")
				if err != nil {
					return nil, nil, err
				}
				v = n
			}
		}
		fields[key] = v
	}
	if tool == "update_record" {
		if raw, ok := args["clear_fields"].([]any); ok {
			for _, x := range raw {
				k, _ := x.(string)
				if references[k] == "" || !slices.Contains(strings.Fields(c.fields), k) {
					return nil, nil, userError("clear_fields can only name reference fields of " + c.name)
				}
				fields[k+"_id"] = nil
			}
		}
	}
	if tool != "update_record" && tool != "list_records" {
		for _, date := range []string{"spent_on", "received_on", "saved_on", "transferred_on", "txn_on"} {
			if strings.Contains(c.fields, date) && fields[date] == nil {
				fields[date] = t.now().In(t.loc).Format(time.DateOnly)
			}
		}
		if c.name == "recurring" && fields["active"] == nil {
			fields["active"] = true
		}
	}
	if tool == "draft_entry" {
		return map[string]any{"collection": c.name, "record": fields}, nil, nil
	}
	if tool == "set_budget" {
		var in fintrack.BudgetInput
		if err := decode(fields, &in); err != nil {
			return nil, nil, err
		}
		in, err := in.Clean()
		if err != nil {
			return nil, nil, err
		}
		saved, err := t.finance.SetBudget(ctx, in)
		if err != nil {
			return nil, nil, err
		}
		out := map[string]any{"collection": "budgets", "record": saved}
		return out, &Action{Kind: tool, Money: out}, nil
	}
	switch c.name {
	case "expenses":
		return runRecord(ctx, t, t.finance.Expenses(), c.name, tool, args, fields)
	case "income":
		return runRecord(ctx, t, t.finance.Income(), c.name, tool, args, fields)
	case "transfers":
		return runRecord(ctx, t, t.finance.Transfers(), c.name, tool, args, fields)
	case "savings":
		return runRecord(ctx, t, t.finance.Savings(), c.name, tool, args, fields)
	case "investments":
		return runRecord(ctx, t, t.finance.Investments(), c.name, tool, args, fields)
	case "holdings":
		return runRecord(ctx, t, t.finance.Holdings(), c.name, tool, args, fields)
	case "accounts":
		return runRecord(ctx, t, t.finance.Accounts(), c.name, tool, args, fields)
	case "recurring":
		return runRecord(ctx, t, t.finance.Recurring(), c.name, tool, args, fields)
	case "categories":
		return runRecord(ctx, t, t.finance.Categories(), c.name, tool, args, fields)
	case "income-sources":
		return runRecord(ctx, t, t.finance.IncomeSources(), c.name, tool, args, fields)
	case "budgets":
		return runRecord(ctx, t, t.finance.Budgets(), c.name, tool, args, fields)
	}
	return nil, nil, userError("unknown collection")
}
func runRecord[In interface{ Clean() (In, error) }, Out any](ctx context.Context, t *toolbox, repo fintrack.Repo[In, Out], c, tool string, args, fields map[string]any) (map[string]any, *Action, error) {
	if tool == "list_records" {
		var f fintrack.ListFilter
		if err := decode(args, &f); err != nil {
			return nil, nil, err
		}
		for _, day := range []string{f.From, f.To} {
			if day != "" {
				if _, err := time.Parse(time.DateOnly, day); err != nil {
					return nil, nil, userError("invalid date")
				}
			}
		}
		if f.To != "" && f.From > f.To {
			return nil, nil, userError("invalid date range")
		}
		if f.Offset < 0 {
			return nil, nil, userError("invalid offset")
		}
		if f.Limit <= 0 {
			f.Limit = defaultTop
		}
		f.Limit = min(f.Limit, maxListed)
		if id, ok := fields["category_id"].(int64); ok {
			f.CategoryID = &id
		}
		if id, ok := fields["account_id"].(int64); ok {
			f.AccountID = &id
		}
		if id, ok := fields["holding_id"].(int64); ok {
			f.HoldingID = &id
		}
		rows, total, err := repo.List(ctx, f)
		return map[string]any{"collection": c, "records": rows, "total": total}, nil, err
	}
	var in In
	var id int64
	accounts := map[int64]bool{}
	track := func(v Out) {
		var links struct {
			Account int64 `json:"account_id"`
			From    int64 `json:"from_account_id"`
			To      int64 `json:"to_account_id"`
			ID      int64
		}
		b, _ := json.Marshal(v)
		_ = json.Unmarshal(b, &links)
		for _, x := range []int64{links.Account, links.From, links.To} {
			if x > 0 {
				accounts[x] = true
			}
		}
		if c == "accounts" {
			accounts[links.ID] = true
		}
	}
	if tool == "update_record" {
		var key struct{ ID int64 }
		if err := decode(args, &key); err != nil || key.ID <= 0 {
			return nil, nil, userError("positive record id required")
		}
		id = key.ID
		old, err := repo.Get(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		track(old)
		b, _ := json.Marshal(old)
		if err = json.Unmarshal(b, &in); err != nil {
			return nil, nil, err
		}
		if len(fields) == 0 {
			return nil, nil, userError("supply a field to update")
		}
	}
	if err := decode(fields, &in); err != nil {
		return nil, nil, err
	}
	in, err := in.Clean()
	if err != nil {
		return nil, nil, err
	}
	var saved Out
	if id > 0 {
		saved, err = repo.Replace(ctx, id, in)
	} else {
		saved, err = repo.Create(ctx, in)
	}
	if err != nil {
		return nil, nil, err
	}
	track(saved)
	out := map[string]any{"collection": c, "record": saved}
	var balances []fintrack.Account
	for account := range accounts {
		v, e := t.finance.Accounts().Get(ctx, account)
		if e != nil {
			out["balance_warning"] = "Record saved. Balance refresh unavailable."
			continue
		}
		balances = append(balances, v)
	}
	out["balances"] = balances
	return out, &Action{Kind: tool, Money: out}, nil
}
