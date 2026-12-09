package handlers

import (
	"goledgerly/internal/company"
	"net/http"
)

// CompanyHandler serves GET/PUT /api/v1/company.
type CompanyHandler struct {
	svc *company.Service
}

// NewCompanyHandler constructs a CompanyHandler.
func NewCompanyHandler(svc *company.Service) *CompanyHandler {
	return &CompanyHandler{svc: svc}
}

// Get handles GET /api/v1/company.
func (h *CompanyHandler) Get(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	comp, err := h.svc.Get(r.Context(), companyID)
	if err != nil {
		writeMappedError(w, err, nil)
		return
	}
	WriteJSON(w, http.StatusOK, comp)
}

// Update handles PUT /api/v1/company.
func (h *CompanyHandler) Update(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	var req company.UpdateCompanyInput
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "invalid request payload")
		return
	}

	comp, err := h.svc.Update(r.Context(), companyID, req)
	if err != nil {
		writeMappedError(w, err, nil)
		return
	}
	WriteJSON(w, http.StatusOK, comp)
}
