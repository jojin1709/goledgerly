package handlers

import (
	"goledgerly/internal/party"
	"net/http"
)

// PartyHandler serves customer/supplier REST endpoints.
type PartyHandler struct {
	svc *party.Service
}

// NewPartyHandler constructs a PartyHandler.
func NewPartyHandler(svc *party.Service) *PartyHandler {
	return &PartyHandler{svc: svc}
}

// Create handles POST /api/v1/parties.
func (h *PartyHandler) Create(w http.ResponseWriter, r *http.Request) {
	companyID, userID := authContext(r)
	var req party.CreatePartyInput
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "invalid request payload")
		return
	}
	req.CompanyID = companyID
	req.CreatedByUserID = userID

	res, err := h.svc.Create(r.Context(), req)
	if err != nil {
		writeMappedError(w, err, party.ErrDuplicateParty)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

// List handles GET /api/v1/parties.
func (h *PartyHandler) List(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	page, pageSize := parsePagination(r)
	items, total, err := h.svc.List(r.Context(), party.ListFilter{
		CompanyID: companyID,
		Query:     r.URL.Query().Get("q"),
		PartyType: r.URL.Query().Get("party_type"),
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

// Get handles GET /api/v1/parties/{id}.
func (h *PartyHandler) Get(w http.ResponseWriter, r *http.Request) {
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

// Update handles PUT /api/v1/parties/{id}.
func (h *PartyHandler) Update(w http.ResponseWriter, r *http.Request) {
	companyID, _ := authContext(r)
	id, err := parsePathID(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	var req party.UpdatePartyInput
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "invalid request payload")
		return
	}
	res, err := h.svc.Update(r.Context(), companyID, id, req)
	if err != nil {
		writeMappedError(w, err, party.ErrDuplicateParty)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}
