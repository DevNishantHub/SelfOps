package fintrack

import (
	"net/http"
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
// Each of the six record collections has the same four routes (list, create,
// replace, delete):
//
//	GET    /fintrack/{collection}        list (filters: see parseFilter); total in X-Total-Count
//	POST   /fintrack/{collection}        create
//	PUT    /fintrack/{collection}/{id}   replace all fields of one record
//	DELETE /fintrack/{collection}/{id}   delete
//
// where {collection} is one of: categories, accounts, income, expenses,
// investments, savings. Plus the dashboard:
//
//	GET /fintrack/summary   totals for a period (see summary)
func (h *Handler) Register(mux *http.ServeMux) {
	mount(mux, "categories", h.store.Categories())
	mount(mux, "accounts", h.store.Accounts())
	mount(mux, "income", h.store.Income())
	mount(mux, "expenses", h.store.Expenses())
	mount(mux, "investments", h.store.Investments())
	mount(mux, "savings", h.store.Savings())
	mux.HandleFunc("GET /fintrack/summary", h.summary)
}

// mount registers the list, create, replace and delete routes of one collection.
func mount[In interface{ Clean() (In, error) }, Out any](mux *http.ServeMux, name string, repo Repo[In, Out]) {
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

	mux.HandleFunc("POST "+base, func(w http.ResponseWriter, r *http.Request) {
		in, ok := readInput[In](w, r)
		if !ok {
			return
		}
		out, err := repo.Create(r.Context(), in)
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
		out, err := repo.Replace(r.Context(), id, in)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("DELETE "+base+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		if err := repo.Delete(r.Context(), id); err != nil {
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
//	category_id=3                    expenses only
//	account_id=2                     savings only
//	kind=earned|other                income only
//	type=stocks|gold|...             investments only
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
	if f.Kind = q.Get("kind"); f.Kind != "" && !oneOf(f.Kind, IncomeKinds) {
		return f, invalid("kind must be one of: %s", strings.Join(IncomeKinds, ", "))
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
