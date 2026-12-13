package users

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/DevNishantHub/SelfOps/Backend/internal/userctx"
)

const (
	pgUniqueViolation = "23505"
	adoptLockID       = 735120042
)

// dataTables are the tables that hold a person's records, parents first. Rows
// that were saved before accounts existed are given to the admin, in this
// order so that every reference stays inside one user's data.
var dataTables = []string{
	"habtrack_categories", "habtrack_tasks",
	"fintrack_categories", "fintrack_accounts", "fintrack_income_sources", "fintrack_holdings",
	"fintrack_account_checks", "fintrack_income", "fintrack_expenses", "fintrack_investments",
	"fintrack_savings", "fintrack_transfers", "fintrack_budgets", "fintrack_recurring",
}

// PostgresStore keeps users in PostgreSQL.
type PostgresStore struct{ db *sql.DB }

// NewPostgresStore wraps an open database handle.
func NewPostgresStore(db *sql.DB) *PostgresStore { return &PostgresStore{db: db} }

const userColumns = `id, email, name, role, active, created_at, last_login`

type scanner interface{ Scan(dest ...any) error }

func scan(r scanner, withAvatar bool) (User, error) {
	var u User
	dest := []any{&u.ID, &u.Email, &u.Name, &u.Role, &u.Active, &u.CreatedAt, &u.LastLogin}
	var data []byte
	var mime sql.NullString
	if withAvatar {
		dest = append(dest, &data, &mime)
	}
	if err := r.Scan(dest...); err != nil {
		return User{}, err
	}
	if withAvatar {
		u.Avatar = avatarDataURL(data, mime.String)
	}
	return u, nil
}

func mapNoRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// EnsureAdmin makes email the one admin (creating it on first run) and gives
// any records saved before accounts existed to that admin. It is safe to run
// on every start. Any other account that was admin before keeps normal access.
func (s *PostgresStore) EnsureAdmin(ctx context.Context, email string) (User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, adoptLockID); err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET role = 'user' WHERE role = 'admin' AND email <> $1`, email); err != nil {
		return User{}, err
	}
	u, err := scan(tx.QueryRowContext(ctx, `
		INSERT INTO users (email, role, active) VALUES ($1, 'admin', true)
		ON CONFLICT (email) DO UPDATE SET role = 'admin', active = true
		RETURNING `+userColumns, email), false)
	if err != nil {
		return User{}, err
	}
	for _, table := range dataTables { // constants above, never user input
		if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET user_id = $1 WHERE user_id IS NULL`, u.ID); err != nil {
			return User{}, err
		}
		if _, err := tx.ExecContext(ctx, `ALTER TABLE `+table+` ALTER COLUMN user_id SET NOT NULL`); err != nil {
			return User{}, err
		}
	}
	if err := SeedDefaults(ctx, tx, u.ID); err != nil {
		return User{}, err
	}
	return u, tx.Commit()
}

// Authorize is called after Google has proven that sub owns email. It lets the
// person in only if the admin gave that address access and it is not disabled,
// and it remembers the Google account so the address cannot later be claimed by
// a different one.
func (s *PostgresStore) Authorize(ctx context.Context, email, sub, name string) (User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	var (
		id     int64
		active bool
		known  sql.NullString
	)
	err = tx.QueryRowContext(ctx, `SELECT id, active, google_sub FROM users WHERE email = $1 FOR UPDATE`, email).Scan(&id, &active, &known)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return User{}, ErrNotAllowed
	case err != nil:
		return User{}, err
	case !active:
		return User{}, ErrDisabled
	case known.Valid && known.String != sub:
		return User{}, ErrIdentity
	}
	if name, err = CleanName(name); err != nil {
		name = ""
	}
	u, err := scan(tx.QueryRowContext(ctx, `
		UPDATE users SET google_sub = $2, last_login = now(),
		       name = CASE WHEN name = '' THEN $3 ELSE name END
		WHERE id = $1 RETURNING `+userColumns, id, sub, name), false)
	if err != nil {
		if isUnique(err) { // the Google account is already attached to another user
			return User{}, ErrIdentity
		}
		return User{}, err
	}
	return u, tx.Commit()
}

// Get returns one user without the avatar (used on every request).
func (s *PostgresStore) Get(ctx context.Context, id int64) (User, error) {
	u, err := scan(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id), false)
	return u, mapNoRows(err)
}

// GetWithAvatar returns one user including the avatar.
func (s *PostgresStore) GetWithAvatar(ctx context.Context, id int64) (User, error) {
	u, err := scan(s.db.QueryRowContext(ctx, `SELECT `+userColumns+`, avatar, avatar_type FROM users WHERE id = $1`, id), true)
	return u, mapNoRows(err)
}

// List returns everyone with access, admin first.
func (s *PostgresStore) List(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+userColumns+`, avatar, avatar_type FROM users
		ORDER BY (role = 'admin') DESC, lower(email)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scan(rows, true)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Execer is satisfied by *sql.DB and *sql.Tx.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// SeedDefaults gives a user the starting income sources every account has. It
// is safe to repeat.
func SeedDefaults(ctx context.Context, db Execer, userID int64) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO fintrack_income_sources (name, kind, user_id) VALUES
			('Salary', 'earned', $1), ('Freelance', 'earned', $1), ('Business', 'earned', $1),
			('Gift', 'other', $1), ('Other', 'other', $1)
		ON CONFLICT (user_id, lower(name)) DO NOTHING`, userID)
	return err
}

// Add gives a Gmail address access. The person signs in with Google as usual.
func (s *PostgresStore) Add(ctx context.Context, email string) (User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	u, err := scan(tx.QueryRowContext(ctx,
		`INSERT INTO users (email) VALUES ($1) RETURNING `+userColumns, email), false)
	if isUnique(err) {
		return User{}, ErrExists
	}
	if err != nil {
		return User{}, err
	}
	if err := SeedDefaults(ctx, tx, u.ID); err != nil {
		return User{}, err
	}
	return u, tx.Commit()
}

// SetActive switches a user's access on or off. Their records are kept.
func (s *PostgresStore) SetActive(ctx context.Context, id int64, active bool) (User, error) {
	u, err := scan(s.db.QueryRowContext(ctx, `
		UPDATE users SET active = $2 WHERE id = $1 AND role <> 'admin' RETURNING `+userColumns, id, active), false)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, s.missingOrAdmin(ctx, id)
	}
	return u, err
}

// Delete removes a user and every record they saved.
func (s *PostgresStore) Delete(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = $1 AND role <> 'admin'`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return s.missingOrAdmin(ctx, id)
	}
	// Saved responses of this person's writes are theirs too.
	if _, err := tx.ExecContext(ctx, `DELETE FROM request_receipts WHERE request_key LIKE $1`, userctx.KeyPrefix(id)+"%"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PostgresStore) missingOrAdmin(ctx context.Context, id int64) error {
	var one int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM users WHERE id = $1`, id).Scan(&one); err != nil {
		return mapNoRows(err)
	}
	return ErrProtected
}

// UpdateProfile changes the display name of a user's own profile.
func (s *PostgresStore) UpdateProfile(ctx context.Context, id int64, name string) (User, error) {
	u, err := scan(s.db.QueryRowContext(ctx, `
		UPDATE users SET name = $2
		WHERE id = $1 RETURNING `+userColumns+`, avatar, avatar_type`, id, name), true)
	return u, mapNoRows(err)
}

// SetAvatar stores (or, with nil data, removes) a user's picture.
func (s *PostgresStore) SetAvatar(ctx context.Context, id int64, data []byte, mime string) (User, error) {
	var typ any
	if data != nil {
		typ = mime
	}
	u, err := scan(s.db.QueryRowContext(ctx, `
		UPDATE users SET avatar = $2, avatar_type = $3 WHERE id = $1
		RETURNING `+userColumns+`, avatar, avatar_type`, id, data, typ), true)
	return u, mapNoRows(err)
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == pgUniqueViolation
}
