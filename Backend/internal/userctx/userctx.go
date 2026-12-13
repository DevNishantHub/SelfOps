// Package userctx carries the signed-in user's ID through a request's context,
// so every data store can scope its queries to that user. Stores fail closed:
// without a user in the context they refuse to run.
package userctx

import (
	"context"
	"errors"
	"strconv"
)

// ErrNoUser is returned by stores when a request reaches them without a
// signed-in user. It is a programming error, never a client error.
var ErrNoUser = errors.New("no signed-in user in request context")

type key struct{}

// With returns a context that carries user id.
func With(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, key{}, id)
}

// ID returns the signed-in user's ID, or ErrNoUser.
func ID(ctx context.Context) (int64, error) {
	id, ok := ctx.Value(key{}).(int64)
	if !ok || id <= 0 {
		return 0, ErrNoUser
	}
	return id, nil
}

// KeyPrefix scopes an idempotency key to one user, so two people can never
// collide on, or replay, each other's saved responses. Receipts store keys as
// KeyPrefix(id) + the client's key.
func KeyPrefix(id int64) string { return "u" + strconv.FormatInt(id, 10) + ":" }
