package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sync/atomic"
)

func handleHealth(w http.ResponseWriter, r *http.Request) {
	body := "OK"

	w.WriteHeader(200)
	w.Header().Add("Content-Type", "text/plain; charset=utf-8")
	if _, err := w.Write([]byte(body)); err != nil {
		writeErr(w, fmt.Errorf("error writing response: %w", err), 500)
		return
	}
}

func handleValidateChirp(w http.ResponseWriter, r *http.Request) {
	type req struct {
		Body string `json:"body"`
	}
	type res struct {
		Valid bool `json:"valid"`
	}

	params := req{}

	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		writeErr(w, fmt.Errorf("error decoding JSON: %w", err), 400)
		return
	}

	isValid := len(params.Body) <= 140

	resBody := res{Valid: isValid}

	resBytes, err := json.Marshal(resBody)
	if err != nil {
		writeErr(w, fmt.Errorf("error encoding JSON: %w", err), 500)
		return
	}

	code := 200
	if !isValid {
		code = 400
	}

	writeJson(w, resBytes, code)
}

type apiConfig struct {
	fileserverHits atomic.Int32
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func (cfg *apiConfig) handleMetrics(w http.ResponseWriter, r *http.Request) {
	body := fmt.Sprintf(`<html>
  <body>
    <h1>Welcome, Chirpy Admin</h1>
    <p>Chirpy has been visited %d times!</p>
  </body>
</html>`, cfg.fileserverHits.Load())

	w.Header().Add("Content-Type", "text/html; charset=utf-8")
	if _, err := w.Write([]byte(body)); err != nil {
		writeErr(w, fmt.Errorf("error sending HTML: %w", err), 500)
		return
	}
}

func (cfg *apiConfig) handleReset(w http.ResponseWriter, r *http.Request) {
	cfg.fileserverHits.Store(0)
	w.WriteHeader(200)
}

func main() {
	apiCfg := apiConfig{}
	mux := &http.ServeMux{}

	mux.Handle("/app/", apiCfg.middlewareMetricsInc(
		http.StripPrefix("/app/", http.FileServer(http.Dir(".")))))

	mux.HandleFunc("GET /api/healthz", handleHealth)
	mux.HandleFunc("POST /api/validate_chirp", handleValidateChirp)

	mux.HandleFunc("GET /admin/metrics", apiCfg.handleMetrics)
	mux.HandleFunc("POST /admin/reset", apiCfg.handleReset)

	server := http.Server{
		Handler: mux,
		Addr:    ":8080",
	}

	if err := server.ListenAndServe(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
