// Package users holds the people who may sign in to SelfOps: their profile,
// avatar and settings, plus the admin-only list of who is allowed in.
package users

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Roles. Exactly one account is the admin: the address in AUTH_ALLOWED_EMAIL.
const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// Errors the store and handler share.
var (
	ErrNotFound   = errors.New("user not found")
	ErrNotAllowed = errors.New("this account has not been given access")
	ErrDisabled   = errors.New("this account has been disabled")
	ErrIdentity   = errors.New("this email belongs to a different Google account")
	ErrExists     = errors.New("that email already has access")
	ErrProtected  = errors.New("the admin account cannot be changed here")
)

// ValidationError is a problem with what the client sent.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, a ...any) error {
	return &ValidationError{Msg: fmt.Sprintf(format, a...)}
}

// User is one person with access. Avatar is a data: URL, set only where the
// avatar was asked for.
type User struct {
	ID        int64      `json:"id"`
	Email     string     `json:"email"`
	Name      string     `json:"name"`
	Role      string     `json:"role"`
	Active    bool       `json:"active"`
	Avatar    *string    `json:"avatar"`
	CreatedAt time.Time  `json:"created_at"`
	LastLogin *time.Time `json:"last_login"`
}

// IsAdmin reports whether u may use the admin page.
func (u User) IsAdmin() bool { return u.Role == RoleAdmin && u.Active }

// avatarDataURL builds the data: URL shown in <img src>.
func avatarDataURL(data []byte, mime string) *string {
	if len(data) == 0 || mime == "" {
		return nil
	}
	s := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	return &s
}

// ValidAccessEmail is the rule for addresses the admin may add: a Gmail
// address, which is what Google sign-in is used with here. The admin address
// itself comes from the environment and may be any Google account.
func ValidAccessEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	local, domain, ok := strings.Cut(email, "@")
	if !ok || local == "" || len(email) > 254 || strings.ContainsAny(email, " ,;<>\"'\\") || strings.Contains(domain, "@") {
		return "", invalid("enter a valid Gmail address, like name@gmail.com")
	}
	if domain != "gmail.com" && domain != "googlemail.com" {
		return "", invalid("only Gmail addresses (@gmail.com) can be given access")
	}
	for _, r := range email {
		if r > unicode.MaxASCII || unicode.IsControl(r) {
			return "", invalid("enter a valid Gmail address, like name@gmail.com")
		}
	}
	return email, nil
}

// CleanName trims a display name and rejects control characters.
func CleanName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if utf8.RuneCountInString(name) > 80 {
		return "", invalid("name must be 80 characters or fewer")
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", invalid("name cannot contain control characters")
		}
	}
	return name, nil
}
