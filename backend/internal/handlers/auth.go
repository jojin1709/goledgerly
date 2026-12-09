package handlers

import (
	"errors"
	"goledgerly/internal/auth"
	"net/http"
)

// AuthHandler serves authentication endpoints.
type AuthHandler struct {
	svc *auth.Service
}

// NewAuthHandler constructs an AuthHandler.
func NewAuthHandler(svc *auth.Service) *AuthHandler {
	return &AuthHandler{svc: svc}
}

type loginRequest struct {
	CompanyID int64  `json:"company_id"`
	Username  string `json:"username"`
	Password  string `json:"password"`
}

// Login handles POST /api/v1/auth/login.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "invalid request payload")
		return
	}
	if req.CompanyID <= 0 {
		req.CompanyID = 1
	}

	res, err := h.svc.Login(r.Context(), req.CompanyID, req.Username, req.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			WriteError(w, http.StatusUnauthorized, "invalid_credentials", "invalid username or password")
			return
		}
		WriteError(w, http.StatusInternalServerError, "internal_error", "authentication service error")
		return
	}

	WriteJSON(w, http.StatusOK, res)
}
