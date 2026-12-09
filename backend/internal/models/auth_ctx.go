package models

import "context"

type authCtxKey struct{}

// AuthClaims holds authenticated session metadata in request context.
type AuthClaims struct {
	UserID    int64
	CompanyID int64
	Username  string
	Role      UserRole
}

// WithAuthClaims attaches AuthClaims to ctx.
func WithAuthClaims(ctx context.Context, c AuthClaims) context.Context {
	return context.WithValue(ctx, authCtxKey{}, c)
}

// AuthClaimsFromContext retrieves AuthClaims from ctx if present.
func AuthClaimsFromContext(ctx context.Context) (AuthClaims, bool) {
	c, ok := ctx.Value(authCtxKey{}).(AuthClaims)
	return c, ok
}
