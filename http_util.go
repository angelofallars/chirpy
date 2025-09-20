package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
)

type errRes struct {
	Error string `json:"error"`
}

func writeErr(w http.ResponseWriter, err error, code int) {
	bytes, err := json.Marshal(errRes{Error: err.Error()})
	if err != nil {
		slog.Error("Error marshaling error response", "err", err)
		w.WriteHeader(500)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if _, err := w.Write(bytes); err != nil {
		slog.Error("Error writing error response", "err", err)
	}
}

func writeJson(w http.ResponseWriter, v any, code int) {
	bytes, err := json.Marshal(v)
	if err != nil {
		writeErr(w, fmt.Errorf("error encoding JSON: %w", err), 500)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if _, err := w.Write(bytes); err != nil {
		slog.Error("Error writing response", "err", err)
	}
}
