package server

import (
	_ "embed"
	"net/http"
)

//go:embed openapi.json
var openAPISpecBytes []byte

func serveOpenAPISpec(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(openAPISpecBytes)
}
