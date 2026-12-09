package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"goledgerly/internal/config"
	"goledgerly/internal/models"
	"net/http"
	"slices"
	"strings"
	"time"
)

type contextKey string

const claimsContextKey contextKey = "auth_claims"

// Claims represents an authenticated user session.
type Claims struct {
	UserID    int64           `json:"uid"`
	CompanyID int64           `json:"cid"`
	Username  string          `json:"sub"`
	Role      models.UserRole `json:"role"`
	ExpiresAt int64           `json:"exp"`
}

// SignToken creates an HMAC-SHA256 signed bearer token.
func SignToken(secret string, claims Claims) (string, error) {
	if len(secret) < 16 {
		return "", errors.New("auth secret must be at least 16 characters")
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(encoded))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encoded + "." + sig, nil
}

// VerifyToken validates an HMAC-SHA256 signed bearer token and checks expiry.
func VerifyToken(secret, token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return Claims{}, errors.New("malformed token")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0]))
	expectedSig := mac.Sum(nil)

	actualSig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, errors.New("invalid token signature encoding")
	}
	if !hmac.Equal(actualSig, expectedSig) {
		return Claims{}, errors.New("invalid token signature")
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Claims{}, errors.New("invalid token payload encoding")
	}
	var claims Claims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return Claims{}, errors.New("invalid token claims")
	}
	if claims.ExpiresAt > 0 && time.Now().UTC().Unix() > claims.ExpiresAt {
		return Claims{}, errors.New("token expired")
	}
	return claims, nil
}

// Auth enforces bearer authentication in LAN mode. Public health, version,
// and login endpoints remain accessible without credentials. In local mode, if
// a bearer token is supplied, its claims are still attached to context.
func Auth(cfg config.Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/health" ||
			r.URL.Path == "/api/v1/version" ||
			r.URL.Path == "/api/v1/auth/login" ||
			r.URL.Path == "/api/v1/openapi.json" ||
			r.URL.Path == "/api/v1/swagger.json" {
			next.ServeHTTP(w, r)
			return
		}

		header := strings.TrimSpace(r.Header.Get("Authorization"))
		if cfg.Mode == config.ModeLocal && header == "" {
			next.ServeHTTP(w, r)
			return
		}

		if !strings.HasPrefix(header, "Bearer ") {
			writeMiddlewareError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid Authorization bearer token")
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		claims, err := VerifyToken(cfg.AuthSecret, token)
		if err != nil {
			writeMiddlewareError(w, http.StatusUnauthorized, "unauthorized", err.Error())
			return
		}

		ctx := context.WithValue(r.Context(), claimsContextKey, claims)
		ctx = models.WithAuthClaims(ctx, models.AuthClaims{
			UserID:    claims.UserID,
			CompanyID: claims.CompanyID,
			Username:  claims.Username,
			Role:      claims.Role,
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireRoleIfLAN enforces role-based authorization in LAN mode (and whenever
// authenticated claims are present in local mode).
func RequireRoleIfLAN(cfg config.Config, allowedRoles []models.UserRole, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := r.Context().Value(claimsContextKey).(Claims)
		if !ok {
			if cfg.Mode == config.ModeLocal {
				next.ServeHTTP(w, r)
				return
			}
			writeMiddlewareError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		if !slices.Contains(allowedRoles, claims.Role) {
			writeMiddlewareError(w, http.StatusForbidden, "forbidden", "insufficient role permissions")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireRole enforces role-based authorization on protected handlers when
// running in LAN mode (or when authenticated claims are present).
func RequireRole(allowedRoles []models.UserRole, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := r.Context().Value(claimsContextKey).(Claims)
		if !ok {
			writeMiddlewareError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		if !slices.Contains(allowedRoles, claims.Role) {
			writeMiddlewareError(w, http.StatusForbidden, "forbidden", "insufficient role permissions")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ClaimsFromContext extracts authenticated user claims from request context.
func ClaimsFromContext(ctx context.Context) (Claims, bool) {
	c, ok := ctx.Value(claimsContextKey).(Claims)
	return c, ok
}
