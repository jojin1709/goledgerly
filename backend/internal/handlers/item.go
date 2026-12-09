package handlers

import (
	"goledgerly/internal/inventory"
	"net/http"
)

// ItemHandler serves item catalog and stock adjustment endpoints.
type ItemHandler struct {
	svc *inventory.Service
}

// NewItemHandler constructs an ItemHandler.
func NewItemHandler(svc *inventory.Service) *ItemHandler {
	return &ItemHandler{svc: svc}
}

// Create handles POST /api/v1/items.
func (h *ItemHandler) Create(w http.ResponseWriter, r *http.Request) {
	companyID, userID := authContext(r)
	var req inventory.CreateItemInput
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "invalid request payload")
		return
	}
	req.CompanyID = companyID
	req.CreatedByUserID = userID

	res, err := h.svc.CreateItem(r.Context(), req)
	if err != nil {
		writeMappedError(w, err, inventory.ErrDuplicateItem)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

// List handles GET /api/v1/items.
func (h *ItemHandler) List(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	page, pageSize := parsePagination(r)
	lowStock := r.URL.Query().Get("low_stock") == "true"
	items, total, err := h.svc.ListItems(r.Context(), inventory.ItemFilter{
		CompanyID: companyID,
		Query:     r.URL.Query().Get("q"),
		Category:  r.URL.Query().Get("category"),
		LowStock:  lowStock,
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

// Get handles GET /api/v1/items/{id}.
func (h *ItemHandler) Get(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	id, err := parsePathID(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	res, err := h.svc.GetItem(r.Context(), companyID, id)
	if err != nil {
		writeMappedError(w, err, nil)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// Update handles PUT /api/v1/items/{id}.
func (h *ItemHandler) Update(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	id, err := parsePathID(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var req inventory.UpdateItemInput
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "invalid request payload")
		return
	}
	res, err := h.svc.UpdateItem(r.Context(), companyID, id, req)
	if err != nil {
		writeMappedError(w, err, inventory.ErrDuplicateItem)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// AdjustStock handles POST /api/v1/items/{id}/adjust-stock.
func (h *ItemHandler) AdjustStock(w http.ResponseWriter, r *http.Request) {
	companyID, userID := authContext(r)
	id, err := parsePathID(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var req inventory.AdjustStockInput
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "invalid request payload")
		return
	}
	req.UserID = userID

	res, err := h.svc.AdjustStock(r.Context(), companyID, id, req)
	if err != nil {
		writeMappedError(w, err, nil)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}
