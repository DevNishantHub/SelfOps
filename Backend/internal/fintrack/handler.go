package fintrack

import (
	"net/http"

	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// Handler serves the FinTrack HTTP API on top of a Store.
type Handler struct {
	store Store
	now   func() time.Time // replaceable clock, so tests are deterministic
}

// NewHandler builds a Handler that uses the real clock.
func NewHandler(store Store) *Handler {
	return &Handler{store: store, now: time.Now}
}

// Register adds every FinTrack route to mux. All routes live under /fintrack.
//
// Each record collection has the same four routes (list, create, replace,
// delete):
//
//	GET    /fintrack/{collection}        list (filters: see parseFilter); total in X-Total-Count
//	GET    /fintrack/{collection}/{id}   fetch one record
//	POST   /fintrack/{collection}        create
//	PUT    /fintrack/{collection}/{id}   replace all fields of one record
//	DELETE /fintrack/{collection}/{id}   delete
//
// where {collection} is one of: categories, income-sources, accounts, income,
// expenses, holdings, investments (buys and sells), savings, transfers,
// budgets, recurring. Plus:
//
//	DELETE /fintrack/categories/{id}?reassign_to=3   move expenses to category 3, then delete
//	DELETE /fintrack/categories/{id}?uncategorize=true   delete, leaving expenses without a category
//	DELETE /fintrack/income-sources/{id}?reassign_to=3   move income to source 3, then delete
//	POST   /fintrack/accounts/{id}/reconcile   compare an account with the real balance
//	POST   /fintrack/recurring/run             create entries for every rule that is due
//	GET    /fintrack/summary                   the dashboard totals (see summary)
func (h *Handler) Register(mux *http.ServeMux) {
	mount(mux, "categories", h.store, Store.Categories)
	mount(mux, "income-sources", h.store, Store.IncomeSources)
	mount(mux, "accounts", h.store, Store.Accounts)
	mount(mux, "income", h.store, Store.Income)
	mount(mux, "expenses", h.store, Store.Expenses)
	mount(mux, "holdings", h.store, Store.Holdings)
	mount(mux, "investments", h.store, Store.Investments)
	mount(mux, "savings", h.store, Store.Savings)
	mount(mux, "transfers", h.store, Store.Transfers)
	mux.HandleFunc("PUT /fintrack/budgets", func(w http.ResponseWriter, r *http.Request) {
		in, ok := readInput[BudgetInput](w, r)
		if !ok {
			return
		}
		var out Budget
		err := h.store.Atomic(r.Context(), func(tx Store) error { var e error; out, e = tx.SetBudget(r.Context(), in); return e })
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, 200, out)
	})
	mount(mux, "budgets", h.store, Store.Budgets)
	mount(mux, "recurring", h.store, Store.Recurring)
	mux.HandleFunc("POST /fintrack/accounts/{id}/reconcile", h.reconcile)
	mux.HandleFunc("POST /fintrack/recurring/run", h.runRecurring)
	mux.HandleFunc("GET /fintrack/summary", h.summary)
}

// mount registers the list, create, replace and delete routes of one collection.
func mount[In interface{ Clean() (In, error) }, Out any](mux *http.ServeMux, name string, store Store, selectRepo func(Store) Repo[In, Out]) {
	repo := selectRepo(store)
	base := "/fintrack/" + name

	mux.HandleFunc("GET "+base, func(w http.ResponseWriter, r *http.Request) {
		f, err := parseFilter(r)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		items, total, err := repo.List(r.Context(), f)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		if items == nil {
			items = []Out{} // JSON [] instead of null
		}
		w.Header().Set("X-Total-Count", strconv.Itoa(total))
		writeJSON(w, http.StatusOK, items)
	})

	mux.HandleFunc("GET "+base+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		out, err := repo.Get(r.Context(), id)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("POST "+base, func(w http.ResponseWriter, r *http.Request) {
		in, ok := readInput[In](w, r)
		if !ok {
			return
		}
		var out Out
		err := store.Atomic(r.Context(), func(tx Store) error { var e error; out, e = selectRepo(tx).Create(r.Context(), in); return e })
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, out)
	})

	mux.HandleFunc("PUT "+base+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		in, ok := readInput[In](w, r)
		if !ok {
			return
		}
		var out Out
		err := store.Atomic(r.Context(), func(tx Store) error { var e error; out, e = selectRepo(tx).Replace(r.Context(), id, in); return e })
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})

	// An editor submits the snapshot it opened. Compare editable fields inside
	// the same transaction as the replacement, ignoring derived balances and names.
	mux.HandleFunc("PATCH "+base+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var req struct {
			Original json.RawMessage
			Changes  In
		}
		if err := decodeJSON(w, r, &req); err != nil {
			writeStoreError(w, err)
			return
		}
		var original In
		if err := json.Unmarshal(req.Original, &original); err != nil {
			writeError(w, 400, "missing original record")
			return
		}
		in, err := req.Changes.Clean()
		if err != nil {
			writeStoreError(w, err)
			return
		}
		var out Out
		err = store.Atomic(r.Context(), func(tx Store) error {
			repo := selectRepo(tx)
			row, e := repo.Get(r.Context(), id)
			if e != nil {
				return e
			}
			data, e := json.Marshal(row)
			if e != nil {
				return e
			}
			var current In
			if e = json.Unmarshal(data, &current); e != nil {
				return e
			}
			if !reflect.DeepEqual(current, original) {
				return ErrConflict
			}
			out, e = repo.Replace(r.Context(), id, in)
			return e
		})
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, 200, out)
	})
	mux.HandleFunc("DELETE "+base+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var err error
		if rr, can := any(repo).(Reassigner); can {
			var to *int64
			if to, err = parseOptionalID(r.URL.Query().Get("reassign_to"), "reassign_to"); err == nil {
				orphan := r.URL.Query().Get("uncategorize") == "true"
				if to != nil && orphan {
					err = invalid("use either reassign_to or uncategorize, not both")
				} else {
					err = rr.DeleteReassign(r.Context(), id, to, orphan)
				}
			}
		} else {
			err = repo.Delete(r.Context(), id)
		}
		if err != nil {
			writeStoreError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// readInput decodes and validates a request body. On failure it writes the
// error response and returns false.
func readInput[In interface{ Clean() (In, error) }](w http.ResponseWriter, r *http.Request) (In, bool) {
	var in In
	if err := decodeJSON(w, r, &in); err != nil {
		writeStoreError(w, err)
		return in, false
	}
	in, err := in.Clean()
	if err != nil {
		writeStoreError(w, err)
		return in, false
	}
	return in, true
}

// pathID reads the {id} part of the URL. On failure it writes a 400 and returns false.
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id must be a positive number")
		return 0, false
	}
	return id, true
}

// parseFilter turns list query parameters into a ListFilter, rejecting bad
// values. All are optional:
//
//	from=2026-03-01  to=2026-03-31   inclusive dates
//	category_id=3                    expenses, refunds
//	account_id=2                     anything linked to that account
//	holding_id=4                     investment buys/sells, returns
//	kind=earned|other|return|refund  income (also: buy|sell for investments; expense|income|investment for recurring)
//	type=stocks|gold|...             holdings only
//	limit=50 (max 200)  offset=0
func parseFilter(r *http.Request) (ListFilter, error) {
	q := r.URL.Query()
	f := ListFilter{Limit: defaultLimit}

	var err error
	if f.From, f.To, err = parseRange(q.Get("from"), q.Get("to")); err != nil {
		return f, err
	}
	if f.CategoryID, err = parseOptionalID(q.Get("category_id"), "category_id"); err != nil {
		return f, err
	}
	if f.AccountID, err = parseOptionalID(q.Get("account_id"), "account_id"); err != nil {
		return f, err
	}
	if f.HoldingID, err = parseOptionalID(q.Get("holding_id"), "holding_id"); err != nil {
		return f, err
	}
	if f.Kind = q.Get("kind"); f.Kind != "" && !oneOf(f.Kind, filterKinds) {
		return f, invalid("kind must be one of: %s", strings.Join(filterKinds, ", "))
	}
	if f.Type = q.Get("type"); f.Type != "" && !oneOf(f.Type, InvestmentTypes) {
		return f, invalid("type must be one of: %s", strings.Join(InvestmentTypes, ", "))
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			return f, invalid("limit must be between 1 and %d", maxLimit)
		}
		f.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return f, invalid("offset must be 0 or more")
		}
		f.Offset = n
	}
	return f, nil
}

// filterKinds is every value the kind filter accepts; each list only uses its own.
var filterKinds = []string{"earned", "other", "return", "refund", "buy", "sell", "expense", "income", "investment"}

func parseOptionalID(v, field string) (*int64, error) {
	if v == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return nil, invalid("%s must be a positive number", field)
	}
	return &n, nil
}

// parseRange validates an optional from/to pair of dates.
func parseRange(from, to string) (string, string, error) {
	if from != "" {
		if err := cleanDate("from", from); err != nil {
			return "", "", err
		}
	}
	if to != "" {
		if err := cleanDate("to", to); err != nil {
			return "", "", err
		}
	}
	if from != "" && to != "" && from > to { // YYYY-MM-DD sorts like dates
		return "", "", invalid("from must not be after to")
	}
	return from, to, nil
}

// summary handles GET /fintrack/summary. Optional parameters:
//
//	from=2026-03-01  to=2026-03-31   the period, inclusive (none = all time)
//	today=2026-03-27                 the owner's date, for the monthly average
//	                                 (default: the server's date)
func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to, err := parseRange(q.Get("from"), q.Get("to"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	today := q.Get("today")
	if today == "" {
		today = h.now().Format(dateLayout)
	} else if err := cleanDate("today", today); err != nil {
		writeStoreError(w, err)
		return
	}
	s, err := h.store.Summary(r.Context(), SummaryQuery{From: from, To: to, Today: today})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

// reconcile handles POST /fintrack/accounts/{id}/reconcile.
func (h *Handler) reconcile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	in, ok := readInput[ReconcileInput](w, r)
	if !ok {
		return
	}
	out, err := h.store.Reconcile(r.Context(), id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// runRecurring handles POST /fintrack/recurring/run?today=2026-03-27 (today
// defaults to the server's date). It answers {"created": n}. Running it twice
// in a row creates nothing the second time.
func (h *Handler) runRecurring(w http.ResponseWriter, r *http.Request) {
	today := r.URL.Query().Get("today")
	if today == "" {
		today = h.now().Format(dateLayout)
	} else if err := cleanDate("today", today); err != nil {
		writeStoreError(w, err)
		return
	}
	n, err := h.store.RunRecurring(r.Context(), today)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"created": n})
}
