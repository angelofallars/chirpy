package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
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

var profaneWords []string = []string{
	"kerfuffle",
	"sharbert",
	"fornax",
}

const profaneReplacement = "****"

func handleValidateChirp(w http.ResponseWriter, r *http.Request) {
	type req struct {
		Body string `json:"body"`
	}
	type res struct {
		CleanedBody string `json:"cleaned_body"`
	}

	params := req{}

	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		writeErr(w, fmt.Errorf("error decoding JSON: %w", err), 400)
		return
	}

	const maxLength = 140

	if len(params.Body) > maxLength {
		writeErr(w, fmt.Errorf("length of chirp must be %d characters or less", maxLength), 400)
		return
	}

	words := strings.Split(params.Body, " ")

	filteredWords := []string{}

	for _, word := range words {
		if slices.Contains(profaneWords, strings.ToLower(word)) {
			filteredWords = append(filteredWords, profaneReplacement)
			continue
		}

		filteredWords = append(filteredWords, word)
	}

	cleanedBody := strings.Join(filteredWords, " ")

	resBody := res{
		CleanedBody: cleanedBody,
	}

	writeJson(w, resBody, 200)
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
