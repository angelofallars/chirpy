package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/angelofallars/chirpy/internal/database"
	"github.com/google/uuid"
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

	apiCfg := &apiConfig{
		db: database.New(db),
	}

	mux := &http.ServeMux{}

	mux.Handle("/app/", apiCfg.middlewareMetricsInc(
		http.StripPrefix("/app/", http.FileServer(http.Dir(".")))))

	mux.HandleFunc("GET /api/healthz", handleHealth)
	mux.HandleFunc("POST /api/validate_chirp", handleValidateChirp)

	mux.HandleFunc("POST /api/users", handleCreateUser(apiCfg))

	mux.HandleFunc("POST /api/chirps", handleCreateChirp(apiCfg))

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

func handleCreateUser(cfg *apiConfig) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		type req struct {
			Email string `json:"email"`
		}
		type res struct {
			ID        string `json:"id"`
			CreatedAt string `json:"created_at"`
			UpdatedAt string `json:"updated_at"`
			Email     string `json:"email"`
		}

		var params req
		if err := readJson(w, r, &params); err != nil {
			return
		}

		if !isEmail(params.Email) {
			writeErr(w, 400, errors.New("invalid email address"))
			return
		}

		user, err := cfg.db.CreateUser(r.Context(), params.Email)
		if err != nil {
			if strings.Contains(err.Error(), "duplicate key value") {
				writeErr(w, 409, fmt.Errorf("user with the email '%v' already exists", params.Email))
			} else {
				writeErr(w, 500, fmt.Errorf("error making user: %w", err))
			}
			return
		}

		writeJson(w, 201, res{
			ID:        user.ID.String(),
			CreatedAt: user.CreatedAt.Format(time.RFC3339),
			UpdatedAt: user.UpdatedAt.Format(time.RFC3339),
			Email:     user.Email,
		})
	})
}

func handleCreateChirp(cfg *apiConfig) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		type req struct {
			Body   string `json:"body"`
			UserID string `json:"user_id"`
		}
		type res struct {
			ID        string `json:"id"`
			CreatedAt string `json:"created_at"`
			UpdatedAt string `json:"updated_at"`
			Body      string `json:"body"`
			UserID    string `json:"user_id"`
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

		userId, err := uuid.Parse(params.UserID)
		if err != nil {
			writeErr(w, 400, fmt.Errorf("error parsing 'user_id' UUID: %w", err))
			return
		}

		chirp, err := cfg.db.CreateChirp(r.Context(), database.CreateChirpParams{
			Body:   cleanedBody,
			UserID: userId,
		})
		if err != nil {
			writeErr(w, 500, fmt.Errorf("error making chirp: %w", err))
			return
		}

		writeJson(w, 201, res{
			ID:        chirp.ID.String(),
			CreatedAt: chirp.CreatedAt.Format(time.RFC3339),
			UpdatedAt: chirp.UpdatedAt.Format(time.RFC3339),
			Body:      chirp.Body,
			UserID:    chirp.UserID.String(),
		})
	})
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

	writeJson(w, 200, res{
		CleanedBody: cleanedBody,
	})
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
	if os.Getenv("PLATFORM") != "dev" {
		writeErr(w, 403, errors.New("cannot reset in non-development environment"))
		return
	}

	if err := cfg.db.DeleteAllUsers(r.Context()); err != nil {
		writeErr(w, 500, fmt.Errorf("could not delete all users: %w", err))
		return
	}

	cfg.fileserverHits.Store(0)

	w.WriteHeader(200)
}
