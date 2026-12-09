package handlers

import (
	"goledgerly/internal/billing"
	"net/http"
	"strconv"
)

// PaymentHandler serves payment and receipt endpoints.
type PaymentHandler struct {
	svc *billing.PaymentService
}

// NewPaymentHandler constructs a PaymentHandler.
func NewPaymentHandler(svc *billing.PaymentService) *PaymentHandler {
	return &PaymentHandler{svc: svc}
}

// Create handles POST /api/v1/payments.
func (h *PaymentHandler) Create(w http.ResponseWriter, r *http.Request) {
	companyID, userID := authContext(r)
	var req billing.CreatePaymentRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "invalid request payload")
		return
	}
	req.CompanyID = companyID
	req.CreatedByUserID = userID

	res, err := h.svc.Create(r.Context(), req)
	if err != nil {
		writeMappedError(w, err, nil)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

// List handles GET /api/v1/payments.
func (h *PaymentHandler) List(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	page, pageSize := parsePagination(r)
	var partyID int64
	if raw := r.URL.Query().Get("party_id"); raw != "" {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			partyID = id
		}
	}

	items, total, err := h.svc.List(r.Context(), billing.PaymentListFilter{
		CompanyID: companyID,
		PartyID:   partyID,
		Direction: r.URL.Query().Get("direction"),
		Page:      page,
		PageSize:  pageSize,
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

// Get handles GET /api/v1/payments/{id}.
func (h *PaymentHandler) Get(w http.ResponseWriter, r *http.Request) {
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
