package handlers_test

import (
	"context"
	"encoding/json"
	"goledgerly/internal/config"
	"goledgerly/internal/db"
	"goledgerly/internal/handlers"
	"goledgerly/internal/middleware"
	"goledgerly/internal/models"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestHealthAndVersionEndpoints(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(ctx, db.Options{Path: filepath.Join(t.TempDir(), "http.db")})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	cfg := config.DefaultConfig()
	mux := http.NewServeMux()
	h := handlers.NewSystemHandler(conn, cfg)
	h.RegisterRoutes(mux)

	handler := middleware.CORS(cfg.AllowedOrigins, cfg.AllowCredentials, mux)

	// Health check
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for health, got %d: %s", rec.Code, rec.Body.String())
	}
	var healthResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &healthResp); err != nil {
		t.Fatalf("unmarshal health: %v", err)
	}
	if healthResp["status"] != "healthy" || healthResp["database"] != "ok" {
		t.Fatalf("unexpected health response: %+v", healthResp)
	}

	// Disallowed origin must be rejected
	badOriginReq := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	badOriginReq.Header.Set("Origin", "http://evil.example.com")
	badOriginRec := httptest.NewRecorder()
	handler.ServeHTTP(badOriginRec, badOriginReq)
	if badOriginRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed origin, got %d", badOriginRec.Code)
	}

	// Version check
	verReq := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	verRec := httptest.NewRecorder()
	handler.ServeHTTP(verRec, verReq)
	if verRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for version, got %d", verRec.Code)
	}
}

func TestLANAuthAndRoleMiddleware(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Mode = config.ModeLAN
	cfg.Host = "0.0.0.0"
	cfg.AuthSecret = "test-lan-secret-1234567890"
	cfg.AllowedOrigins = []string{"http://192.168.1.50:5173"}

	protected := middleware.Auth(cfg, middleware.RequireRole([]models.UserRole{models.RoleAdmin}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	// Missing token -> 401
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/protected", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// Cashier token on Admin-only route -> 403
	cashierTok, err := middleware.SignToken(cfg.AuthSecret, middleware.Claims{
		UserID:    2,
		CompanyID: 1,
		Username:  "counter1",
		Role:      models.RoleCashier,
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	reqCashier := httptest.NewRequest(http.MethodGet, "/api/v1/protected", nil)
	reqCashier.Header.Set("Authorization", "Bearer "+cashierTok)
	recCashier := httptest.NewRecorder()
	protected.ServeHTTP(recCashier, reqCashier)
	if recCashier.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cashier on admin route, got %d", recCashier.Code)
	}

	// Admin token -> 200
	adminTok, err := middleware.SignToken(cfg.AuthSecret, middleware.Claims{
		UserID:    1,
		CompanyID: 1,
		Username:  "owner",
		Role:      models.RoleAdmin,
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	reqAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/protected", nil)
	reqAdmin.Header.Set("Authorization", "Bearer "+adminTok)
	recAdmin := httptest.NewRecorder()
	protected.ServeHTTP(recAdmin, reqAdmin)
	if recAdmin.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin, got %d", recAdmin.Code)
	}
}
