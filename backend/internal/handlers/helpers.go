package handlers

import (
	"database/sql"
	"errors"
	"goledgerly/internal/models"
	"net/http"
	"strconv"
	"strings"
)

func authContext(r *http.Request) (companyID int64, userID *int64) {
	if claims, ok := models.AuthClaimsFromContext(r.Context()); ok {
		uid := claims.UserID
		return claims.CompanyID, &uid
	}
	return 1, nil
}

func parsePathID(r *http.Request, name string) (int64, error) {
	raw := strings.TrimSpace(r.PathValue(name))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid resource ID")
	}
	return id, nil
}

func parsePagination(r *http.Request) (page, pageSize int) {
	page = 1
	pageSize = 20
	if v := r.URL.Query().Get("page"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			page = p
		}
	}
	if v := r.URL.Query().Get("page_size"); v != "" {
		if ps, err := strconv.Atoi(v); err == nil && ps > 0 && ps <= 100 {
			pageSize = ps
		}
	}
	return page, pageSize
}

func writeMappedError(w http.ResponseWriter, err error, conflictErr error) {
	if errors.Is(err, sql.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "not_found", "requested record not found")
		return
	}
	if conflictErr != nil && errors.Is(err, conflictErr) {
		WriteError(w, http.StatusConflict, "duplicate_record", err.Error())
		return
	}
	msg := err.Error()
	if strings.Contains(msg, "SQLITE_") || strings.Contains(msg, "database") {
		WriteError(w, http.StatusInternalServerError, "internal_error", "an internal error occurred")
		return
	}
	WriteError(w, http.StatusBadRequest, "validation_error", msg)
}
