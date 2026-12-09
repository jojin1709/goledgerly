package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORSAllowsSameOriginAndConfiguredOrigins(t *testing.T) {
	h := CORS([]string{"http://localhost:5173"}, true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Same-origin request (like <script type="module" crossorigin> on embedded UI).
	reqSame := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/assets/app.js", nil)
	reqSame.Host = "127.0.0.1:8080"
	reqSame.Header.Set("Origin", "http://127.0.0.1:8080")
	recSame := httptest.NewRecorder()
	h.ServeHTTP(recSame, reqSame)
	if recSame.Code != http.StatusOK {
		t.Fatalf("expected 200 for same-origin request, got %d", recSame.Code)
	}

	// Configured dev origin.
	reqDev := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/v1/health", nil)
	reqDev.Host = "127.0.0.1:8080"
	reqDev.Header.Set("Origin", "http://localhost:5173")
	recDev := httptest.NewRecorder()
	h.ServeHTTP(recDev, reqDev)
	if recDev.Code != http.StatusOK {
		t.Fatalf("expected 200 for allowlisted origin, got %d", recDev.Code)
	}

	// Disallowed cross-origin request.
	reqEvil := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/v1/health", nil)
	reqEvil.Host = "127.0.0.1:8080"
	reqEvil.Header.Set("Origin", "http://evil.example")
	recEvil := httptest.NewRecorder()
	h.ServeHTTP(recEvil, reqEvil)
	if recEvil.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed origin, got %d", recEvil.Code)
	}
}
