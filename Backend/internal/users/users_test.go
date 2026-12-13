package users_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/DevNishantHub/SelfOps/Backend/internal/database"
	"github.com/DevNishantHub/SelfOps/Backend/internal/fintrack"
	"github.com/DevNishantHub/SelfOps/Backend/internal/habtrack"
	"github.com/DevNishantHub/SelfOps/Backend/internal/userctx"
	"github.com/DevNishantHub/SelfOps/Backend/internal/users"
	"github.com/DevNishantHub/SelfOps/Backend/internal/users/userstest"
	"github.com/DevNishantHub/SelfOps/Backend/migrations"
)

// newDB returns a connection to a fresh, migrated schema. It needs
// TEST_DATABASE_URL and is skipped without it.
func newDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL tests")
	}
	admin, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	var b [16]byte
	_, _ = rand.Read(b[:])
	schema := "selfops_users_test_" + hex.EncodeToString(b[:])
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP SCHEMA " + schema + " CASCADE") })
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(context.Background(), db, migrations.Files); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestEnsureAdminAdoptsOldRecordsOnce(t *testing.T) {
	db := newDB(t)
	// Records saved before accounts existed have no owner yet.
	for _, q := range []string{
		`INSERT INTO habtrack_categories (name) VALUES ('Study')`,
		`INSERT INTO habtrack_tasks (title, type, category_id) VALUES ('Thesis', 'daily', 1)`,
		`INSERT INTO fintrack_accounts (name, kind, opening_balance_minor) VALUES ('HDFC', 'bank', 100)`,
		`INSERT INTO fintrack_expenses (account_id, amount_minor, spent_on) VALUES (1, 5, '2026-01-01')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	store := users.NewPostgresStore(db)
	ctx := context.Background()
	admin, err := store.EnsureAdmin(ctx, "boss@example.com")
	if err != nil || admin.Role != users.RoleAdmin || !admin.Active {
		t.Fatalf("admin = %+v, %v", admin, err)
	}
	var orphans int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM habtrack_tasks WHERE user_id IS NULL)
		+ (SELECT count(*) FROM fintrack_expenses WHERE user_id IS NULL)
		+ (SELECT count(*) FROM fintrack_income_sources WHERE user_id IS NULL)`).Scan(&orphans); err != nil || orphans != 0 {
		t.Fatalf("orphans = %d, %v", orphans, err)
	}
	// From now on a row without an owner is refused by the database.
	if _, err := db.Exec(`INSERT INTO habtrack_categories (name) VALUES ('x')`); err == nil {
		t.Fatal("a record without a user must be rejected")
	}
	// The admin sees their old data through the normal store.
	tasks, total, err := habtrack.NewPostgresStore(db).ListTasks(userstest.Ctx(admin.ID), habtrack.TaskFilter{Limit: 10})
	if err != nil || total != 1 || tasks[0].CategoryName == nil || *tasks[0].CategoryName != "Study" {
		t.Fatalf("admin tasks = %v %d %v", tasks, total, err)
	}

	// Running again is harmless; changing the admin address demotes the old one.
	again, err := store.EnsureAdmin(ctx, "boss@example.com")
	if err != nil || again.ID != admin.ID {
		t.Fatalf("second run: %+v %v", again, err)
	}
	next, err := store.EnsureAdmin(ctx, "new@example.com")
	if err != nil || next.ID == admin.ID {
		t.Fatalf("new admin: %+v %v", next, err)
	}
	old, _ := store.Get(ctx, admin.ID)
	if old.Role != users.RoleUser || !old.Active {
		t.Fatalf("old admin should be a normal user: %+v", old)
	}
	if _, total, _ := habtrack.NewPostgresStore(db).ListTasks(userstest.Ctx(next.ID), habtrack.TaskFilter{Limit: 10}); total != 0 {
		t.Fatal("the new admin must not inherit the old admin's records")
	}
}

func TestSignInRules(t *testing.T) {
	db := newDB(t)
	store := users.NewPostgresStore(db)
	ctx := context.Background()
	if _, err := store.EnsureAdmin(ctx, "boss@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Authorize(ctx, "nobody@gmail.com", "s0", "N"); err != users.ErrNotAllowed {
		t.Fatalf("unknown = %v", err)
	}
	friend, err := store.Add(ctx, "friend@gmail.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add(ctx, "friend@gmail.com"); err != users.ErrExists {
		t.Fatalf("duplicate add = %v", err)
	}
	u, err := store.Authorize(ctx, "friend@gmail.com", "sub-1", "Friend One")
	if err != nil || u.Name != "Friend One" || u.LastLogin == nil {
		t.Fatalf("first sign-in: %+v %v", u, err)
	}
	// A name the person chose is not overwritten by Google's.
	name := "Fri"
	if _, err := store.UpdateProfile(ctx, friend.ID, name); err != nil {
		t.Fatal(err)
	}
	if u, _ := store.Authorize(ctx, "friend@gmail.com", "sub-1", "Google Name"); u.Name != "Fri" {
		t.Fatalf("name overwritten: %q", u.Name)
	}
	if _, err := store.Authorize(ctx, "friend@gmail.com", "sub-2", "x"); err != users.ErrIdentity {
		t.Fatalf("different Google account = %v", err)
	}
	if _, err := store.SetActive(ctx, friend.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Authorize(ctx, "friend@gmail.com", "sub-1", "x"); err != users.ErrDisabled {
		t.Fatalf("disabled = %v", err)
	}
	// The admin can never be disabled or removed here.
	admin, _ := store.Authorize(ctx, "boss@example.com", "boss-sub", "Boss")
	if _, err := store.SetActive(ctx, admin.ID, false); err != users.ErrProtected {
		t.Fatalf("disable admin = %v", err)
	}
	if err := store.Delete(ctx, admin.ID); err != users.ErrProtected {
		t.Fatalf("delete admin = %v", err)
	}
	if err := store.Delete(ctx, 9999); err != users.ErrNotFound {
		t.Fatalf("delete missing = %v", err)
	}
}

func TestDeleteRemovesEverythingTheUserSaved(t *testing.T) {
	db := newDB(t)
	store := users.NewPostgresStore(db)
	ctx := context.Background()
	if _, err := store.EnsureAdmin(ctx, "boss@example.com"); err != nil {
		t.Fatal(err)
	}
	friend, _ := store.Add(ctx, "friend@gmail.com")
	other, _ := store.Add(ctx, "other@gmail.com")

	fin := fintrack.NewPostgresStore(db)
	for _, u := range []users.User{friend, other} {
		c := userstest.Ctx(u.ID)
		a1, err := fin.Accounts().Create(c, fintrack.AccountInput{Name: "A", Kind: "bank"})
		if err != nil {
			t.Fatal(err)
		}
		a2, _ := fin.Accounts().Create(c, fintrack.AccountInput{Name: "B", Kind: "bank"})
		if _, err := fin.Transfers().Create(c, fintrack.TransferInput{FromAccountID: &a1.ID, ToAccountID: &a2.ID, AmountMinor: 5, TransferredOn: "2026-01-01"}); err != nil {
			t.Fatal(err)
		}
		if _, err := habtrack.NewPostgresStore(db).CreateCategory(c, "Study", nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO request_receipts(request_key, fingerprint) VALUES ($1, 'x'), ($2, 'x')`,
		userctx.KeyPrefix(friend.ID)+"k", userctx.KeyPrefix(other.ID)+"k"); err != nil {
		t.Fatal(err)
	}

	// Transfers use accounts that cannot be deleted while in use; removing the
	// whole user must still work.
	if err := store.Delete(ctx, friend.ID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	count := func(q string, args ...any) int {
		var n int
		if err := db.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM fintrack_accounts WHERE user_id = $1`, friend.ID) +
		count(`SELECT count(*) FROM fintrack_transfers WHERE user_id = $1`, friend.ID) +
		count(`SELECT count(*) FROM habtrack_categories WHERE user_id = $1`, friend.ID) +
		count(`SELECT count(*) FROM fintrack_income_sources WHERE user_id = $1`, friend.ID) +
		count(`SELECT count(*) FROM request_receipts WHERE request_key LIKE $1`, userctx.KeyPrefix(friend.ID)+"%"); n != 0 {
		t.Fatalf("%d leftovers of the removed user", n)
	}
	if count(`SELECT count(*) FROM fintrack_transfers WHERE user_id = $1`, other.ID) != 1 ||
		count(`SELECT count(*) FROM request_receipts WHERE request_key LIKE $1`, userctx.KeyPrefix(other.ID)+"%") != 1 {
		t.Fatal("another user's records were touched")
	}
}

// ---------------------------------------------------------------------------
// HTTP
// ---------------------------------------------------------------------------

type api struct {
	t   *testing.T
	mux http.Handler
	db  *sql.DB
	ctx context.Context
	adm users.User
	st  *users.PostgresStore
}

func newAPI(t *testing.T) *api {
	db := newDB(t)
	st := users.NewPostgresStore(db)
	adm, err := st.EnsureAdmin(context.Background(), "boss@example.com")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	users.NewHandler(st).Register(mux)
	return &api{t: t, mux: mux, db: db, ctx: context.Background(), adm: adm, st: st}
}

func (a *api) do(as int64, method, path string, body []byte, ctype string) (int, map[string]any, []byte) {
	a.t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	rec := httptest.NewRecorder()
	h := http.Handler(a.mux)
	if as != 0 {
		h = userstest.As(a.mux, as)
	}
	h.ServeHTTP(rec, req)
	var out map[string]any
	if strings.HasPrefix(rec.Body.String(), "{") {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec.Code, out, rec.Body.Bytes()
}

func (a *api) json(as int64, method, path, body string) (int, map[string]any) {
	c, o, _ := a.do(as, method, path, []byte(body), "application/json")
	return c, o
}

func TestOnlyTheAdminManagesUsers(t *testing.T) {
	a := newAPI(t)
	if c, _ := a.json(0, "GET", "/account/users", ""); c != 401 {
		t.Fatalf("anonymous list = %d, want 401", c)
	}
	code, friend := a.json(a.adm.ID, "POST", "/account/users", `{"email":" Friend@Gmail.com "}`)
	if code != 201 || friend["email"] != "friend@gmail.com" || friend["role"] != "user" {
		t.Fatalf("add friend: %d %v", code, friend)
	}
	fid := int64(friend["id"].(float64))
	for _, bad := range []string{`{"email":"x@yahoo.com"}`, `{"email":"nope"}`, `{"email":"a@b@gmail.com"}`, `{"email":""}`, `{"email":"x@gmail.com","role":"admin"}`} {
		if c, _ := a.json(a.adm.ID, "POST", "/account/users", bad); c != 400 {
			t.Errorf("add %s = %d, want 400", bad, c)
		}
	}
	if c, _ := a.json(a.adm.ID, "POST", "/account/users", `{"email":"friend@gmail.com"}`); c != 409 {
		t.Errorf("duplicate = %d", c)
	}
	// A normal user is refused on every admin route.
	id := itoa(fid)
	for _, r := range [][3]string{{"GET", "/account/users", ""}, {"POST", "/account/users", `{"email":"z@gmail.com"}`},
		{"PATCH", "/account/users/" + itoa(a.adm.ID), `{"active":false}`}, {"PATCH", "/account/users/" + id, `{"active":false}`},
		{"DELETE", "/account/users/" + id, ""}} {
		if c, _ := a.json(fid, r[0], r[1], r[2]); c != 403 {
			t.Errorf("friend %s %s = %d, want 403", r[0], r[1], c)
		}
	}
	// A disabled admin session (cannot happen, but) or unknown ids never pass.
	if c, _ := a.json(424242, "GET", "/account/users", ""); c != 404 && c != 403 {
		t.Errorf("unknown id = %d", c)
	}
	if c, out := a.json(a.adm.ID, "PATCH", "/account/users/"+id, `{"active":false}`); c != 200 || out["active"] != false {
		t.Fatalf("disable: %d %v", c, out)
	}
	if c, _ := a.json(a.adm.ID, "PATCH", "/account/users/"+itoa(a.adm.ID), `{"active":false}`); c != 403 {
		t.Errorf("disable admin = %d, want 403", c)
	}
	if c, _ := a.json(a.adm.ID, "PATCH", "/account/users/"+id, `{}`); c != 400 {
		t.Errorf("empty patch = %d", c)
	}
	_, list, raw := a.do(a.adm.ID, "GET", "/account/users", nil, "")
	_ = list
	var all []map[string]any
	_ = json.Unmarshal(raw, &all)
	if len(all) != 2 || all[0]["role"] != "admin" {
		t.Fatalf("list = %v", all)
	}
	if c, _, _ := a.do(a.adm.ID, "DELETE", "/account/users/"+id, nil, ""); c != 204 {
		t.Fatalf("delete = %d", c)
	}
	if c, _ := a.json(a.adm.ID, "DELETE", "/account/users/"+id, ""); c != 404 {
		t.Fatalf("delete again = %d", c)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func pngBytes(t *testing.T, w, h int) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestProfileSettingsAndAvatar(t *testing.T) {
	a := newAPI(t)
	friend, _ := a.st.Add(a.ctx, "friend@gmail.com")
	other, _ := a.st.Add(a.ctx, "other@gmail.com")

	if c, me := a.json(friend.ID, "GET", "/account/me", ""); c != 200 || me["email"] != "friend@gmail.com" || me["avatar"] != nil {
		t.Fatalf("me = %d %v", c, me)
	}
	if c, me := a.json(friend.ID, "PATCH", "/account/me", `{"name":"  Fri  "}`); c != 200 || me["name"] != "Fri" {
		t.Fatalf("patch = %d %v", c, me)
	}
	for _, bad := range []string{`{}`, `{"theme":"dark"}`, `{"name":"` + strings.Repeat("x", 81) + `"}`, `{"name":"a\u0000b"}`, `{"role":"admin"}`, `{"email":"x@gmail.com"}`} {
		if c, _ := a.json(friend.ID, "PATCH", "/account/me", bad); c != 400 {
			t.Errorf("patch %.30s = %d, want 400", bad, c)
		}
	}
	// Profile changes only ever touch the signed-in user.
	if _, me := a.json(other.ID, "GET", "/account/me", ""); me["name"] != "" {
		t.Fatalf("other user changed: %v", me)
	}

	good := pngBytes(t, 64, 64)
	if c, me, _ := a.do(friend.ID, "PUT", "/account/me/avatar", good, "image/png"); c != 200 || !strings.HasPrefix(me["avatar"].(string), "data:image/png;base64,") {
		t.Fatalf("avatar upload = %d %v", c, me)
	}
	if _, me := a.json(other.ID, "GET", "/account/me", ""); me["avatar"] != nil {
		t.Fatal("avatar leaked to another user")
	}
	// Admin list carries avatars; plain /me for others does not show them.
	for name, body := range map[string][]byte{
		"not an image":   []byte("<svg xmlns='http://www.w3.org/2000/svg'><script>alert(1)</script></svg>"),
		"html as png":    []byte("<html>"),
		"too many px":    pngBytes(t, 1100, 10),
		"empty":          {},
		"too many bytes": append(append([]byte{}, good...), make([]byte, 300<<10)...),
	} {
		if c, _, _ := a.do(friend.ID, "PUT", "/account/me/avatar", body, "image/png"); c != 400 && c != 413 {
			t.Errorf("%s = %d, want 400/413", name, c)
		}
	}
	if _, me := a.json(friend.ID, "GET", "/account/me", ""); me["avatar"] == nil {
		t.Fatal("a rejected upload removed the existing avatar")
	}
	if c, me := a.json(friend.ID, "DELETE", "/account/me/avatar", ""); c != 200 || me["avatar"] != nil {
		t.Fatalf("remove avatar = %d %v", c, me)
	}
	if c, _ := a.json(0, "GET", "/account/me", ""); c != 401 {
		t.Fatalf("anonymous /me = %d", c)
	}
}
