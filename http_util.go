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

func readJson[T any](w http.ResponseWriter, r *http.Request, v *T) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		err = fmt.Errorf("error decoding JSON: %w", err)
		writeErr(w, 400, err)
		return err
	}

	return nil
}

func writeJson(w http.ResponseWriter, code int, v any) {
	bytes, err := json.Marshal(v)
	if err != nil {
		writeErr(w, 500, fmt.Errorf("error encoding JSON: %w", err))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if _, err := w.Write(bytes); err != nil {
		slog.Error("Error writing response", "err", err)
	}
}

func writeErr(w http.ResponseWriter, code int, err error) {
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
