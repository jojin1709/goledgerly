package handlers

import (
	"goledgerly/internal/reports"
	"net/http"
)

// ReportsHandler serves Phase 4 accounting and inventory report endpoints.
type ReportsHandler struct {
	svc *reports.Service
}

// NewReportsHandler constructs a ReportsHandler.
func NewReportsHandler(svc *reports.Service) *ReportsHandler {
	return &ReportsHandler{svc: svc}
}

// Dashboard handles GET /api/v1/reports/dashboard.
func (h *ReportsHandler) Dashboard(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	res, err := h.svc.GetDashboard(r.Context(), companyID, "")
	if err != nil {
		writeMappedError(w, err, nil)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// GSTSummary handles GET /api/v1/reports/gst-summary?from=YYYY-MM-DD&to=YYYY-MM-DD.
func (h *ReportsHandler) GSTSummary(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	res, err := h.svc.GetGSTSummary(r.Context(), companyID, from, to)
	if err != nil {
		writeMappedError(w, err, nil)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// PartyStatement handles GET /api/v1/reports/party-statement/{id}?from=YYYY-MM-DD&to=YYYY-MM-DD.
func (h *ReportsHandler) PartyStatement(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	partyID, err := parsePathID(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	res, err := h.svc.GetPartyStatement(r.Context(), companyID, partyID, from, to)
	if err != nil {
		writeMappedError(w, err, nil)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// StockSummary handles GET /api/v1/reports/stock-summary.
func (h *ReportsHandler) StockSummary(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	res, err := h.svc.GetStockSummary(r.Context(), companyID)
	if err != nil {
		writeMappedError(w, err, nil)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}
