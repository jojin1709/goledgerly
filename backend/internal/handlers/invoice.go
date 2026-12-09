package handlers

import (
	"goledgerly/internal/billing"
	"net/http"
	"strconv"
)

// InvoiceHandler serves sales and purchase invoice endpoints.
type InvoiceHandler struct {
	svc *billing.InvoiceService
}

// NewInvoiceHandler constructs an InvoiceHandler.
func NewInvoiceHandler(svc *billing.InvoiceService) *InvoiceHandler {
	return &InvoiceHandler{svc: svc}
}

// Create handles POST /api/v1/invoices.
func (h *InvoiceHandler) Create(w http.ResponseWriter, r *http.Request) {
	companyID, userID := authContext(r)
	var req billing.CreateInvoiceRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "invalid request payload")
		return
	}
	req.CompanyID = companyID
	req.CreatedByUserID = userID

	res, err := h.svc.CreateDraft(r.Context(), req)
	if err != nil {
		writeMappedError(w, err, nil)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

// List handles GET /api/v1/invoices.
func (h *InvoiceHandler) List(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	page, pageSize := parsePagination(r)
	var partyID int64
	if raw := r.URL.Query().Get("party_id"); raw != "" {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			partyID = id
		}
	}

	items, total, err := h.svc.List(r.Context(), billing.InvoiceListFilter{
		CompanyID:   companyID,
		InvoiceType: r.URL.Query().Get("invoice_type"),
		Status:      r.URL.Query().Get("status"),
		PartyID:     partyID,
		Page:        page,
		PageSize:    pageSize,
	})
	if err != nil {
		writeMappedError(w, err, nil)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// Get handles GET /api/v1/invoices/{id}.
func (h *InvoiceHandler) Get(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	id, err := parsePathID(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	res, err := h.svc.GetDetail(r.Context(), companyID, id)
	if err != nil {
		writeMappedError(w, err, nil)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// Update handles PUT /api/v1/invoices/{id} for DRAFT invoices only.
func (h *InvoiceHandler) Update(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	id, err := parsePathID(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var req billing.CreateInvoiceRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "invalid request payload")
		return
	}
	res, err := h.svc.UpdateDraft(r.Context(), companyID, id, req)
	if err != nil {
		writeMappedError(w, err, billing.ErrInvalidStateTransition)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// Finalize handles POST /api/v1/invoices/{id}/finalize.
func (h *InvoiceHandler) Finalize(w http.ResponseWriter, r *http.Request) {
	companyID, userID := authContext(r)
	id, err := parsePathID(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	res, err := h.svc.Finalize(r.Context(), companyID, id, userID)
	if err != nil {
		writeMappedError(w, err, billing.ErrInvalidStateTransition)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// Cancel handles POST /api/v1/invoices/{id}/cancel.
func (h *InvoiceHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	companyID, userID := authContext(r)
	id, err := parsePathID(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var req billing.CancelInvoiceRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := DecodeJSON(r, &req); err != nil {
			WriteError(w, http.StatusBadRequest, "invalid_json", "invalid request payload")
			return
		}
	}
	req.UserID = userID

	res, err := h.svc.Cancel(r.Context(), companyID, id, req)
	if err != nil {
		writeMappedError(w, err, billing.ErrInvalidStateTransition)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}
