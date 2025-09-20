package main

import (
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/angelofallars/chirpy/internal/database"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

func main() {
	if err := godotenv.Load(); err != nil {
		slog.Error("Error loading dot env", "err", err)
		os.Exit(1)
	}

	dbURL := os.Getenv("DB_URL")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		slog.Error("Error opening database", "err", err)
		os.Exit(1)
	}

	apiCfg := apiConfig{
		db: database.New(db),
	}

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

func handleHealth(w http.ResponseWriter, r *http.Request) {
	body := "OK"

	w.WriteHeader(200)
	w.Header().Add("Content-Type", "text/plain; charset=utf-8")
	if _, err := w.Write([]byte(body)); err != nil {
		writeErr(w, 500, fmt.Errorf("error writing response: %w", err))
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

	var params req
	if err := readJson(w, r, &params); err != nil {
		return
	}

	const maxLength = 140

	if len(params.Body) > maxLength {
		writeErr(w, 400, fmt.Errorf("length of chirp must be %d characters or less", maxLength))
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

	writeJson(w, 200, resBody)
}

type apiConfig struct {
	fileserverHits atomic.Int32
	db             *database.Queries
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
		writeErr(w, 500, fmt.Errorf("error sending HTML: %w", err))
		return
	}
}

func (cfg *apiConfig) handleReset(w http.ResponseWriter, r *http.Request) {
	cfg.fileserverHits.Store(0)
	w.WriteHeader(200)
}
