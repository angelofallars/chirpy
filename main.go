package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/angelofallars/chirpy/internal/auth"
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

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		slog.Error("'JWT_SECRET' environment variable not found")
		os.Exit(1)
	}

	polkaKey := os.Getenv("POLKA_KEY")
	if polkaKey == "" {
		slog.Error("'POLKA_KEY' secret environment variable not found")
		os.Exit(1)
	}

	apiCfg := &apiConfig{
		db:        database.New(db),
		jwtSecret: jwtSecret,
		polkaKey:  polkaKey,
	}

	mux := &http.ServeMux{}

	mux.Handle("/app/", middlewareMetricsInc(apiCfg,
		http.StripPrefix("/app/", http.FileServer(http.Dir(".")))))

	mux.HandleFunc("GET /api/healthz", handleHealth)

	mux.HandleFunc("POST /api/users", handleCreateUser(apiCfg))
	mux.HandleFunc("POST /api/login", handleLogin(apiCfg))
	mux.HandleFunc("POST /api/refresh", handleRefresh(apiCfg))
	mux.HandleFunc("POST /api/revoke", handleRevoke(apiCfg))

	mux.HandleFunc("PUT /api/users", loggedInMiddleware(apiCfg, handleUpdateUser(apiCfg)))

	mux.HandleFunc("GET /api/chirps/{chirpID}", handleGetChirp(apiCfg))
	mux.HandleFunc("GET /api/chirps", handleGetChirps(apiCfg))
	mux.HandleFunc("POST /api/chirps", loggedInMiddleware(apiCfg, handleCreateChirp(apiCfg)))
	mux.HandleFunc("DELETE /api/chirps/{chirpID}", loggedInMiddleware(apiCfg, handleDeleteChirp(apiCfg)))

	mux.HandleFunc("GET /admin/metrics", handleMetrics(apiCfg))
	mux.HandleFunc("POST /admin/reset", handleReset(apiCfg))

	mux.HandleFunc("POST /api/polka/webhooks", handlePolkaWebhook(apiCfg))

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
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		type res userResource

		var params req
		if err := readJson(w, r, &params); err != nil {
			return
		}

		if !isEmail(params.Email) {
			writeErr(w, 400, errors.New("invalid email address"))
			return
		}

		hashedPassword, err := auth.HashPassword(params.Password)
		if err != nil {
			writeErr(w, 400, fmt.Errorf("password invalid: %w", err))
			return
		}

		user, err := cfg.db.CreateUser(r.Context(), database.CreateUserParams{
			Email:          params.Email,
			HashedPassword: hashedPassword,
		})
		if err != nil {
			if strings.Contains(err.Error(), "duplicate key value") {
				writeErr(w, 409, fmt.Errorf("user with the email '%v' already exists", params.Email))
			} else {
				writeErr(w, 500, fmt.Errorf("error making user: %w", err))
			}
			return
		}

		writeJson(w, 201, res{
			ID:          user.ID.String(),
			CreatedAt:   user.CreatedAt.Format(time.RFC3339),
			UpdatedAt:   user.UpdatedAt.Format(time.RFC3339),
			Email:       user.Email,
			IsChirpyRed: user.IsChirpyRed,
		})
	})
}

const accessTokenExpiresInSeconds int = 60 * 60

func handleLogin(cfg *apiConfig) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		type req struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		type res struct {
			userResource
			Token        string `json:"token"`
			RefreshToken string `json:"refresh_token"`
		}

		var params req
		if err := readJson(w, r, &params); err != nil {
			return
		}

		if !isEmail(params.Email) {
			writeErr(w, 400, errors.New("invalid email address"))
			return
		}

		user, err := cfg.db.GetUserByEmail(r.Context(), params.Email)
		if err != nil {
			writeErr(w, 401, errors.New("incorrect email or password"))
			return
		}

		if err := auth.CheckPasswordHash(params.Password, user.HashedPassword); err != nil {
			writeErr(w, 401, errors.New("incorrect email or password"))
			return
		}

		token, err := auth.MakeJWT(user.ID, cfg.jwtSecret, time.Second*time.Duration(accessTokenExpiresInSeconds))
		if err != nil {
			writeErr(w, 401, fmt.Errorf("making JWT token failed: %w", err))
			return
		}

		refreshTokenID, err := auth.MakeRefreshToken()
		if err != nil {
			writeErr(w, 500, fmt.Errorf("making refresh token failed: %w", err))
			return
		}

		refreshToken, err := cfg.db.CreateRefreshToken(r.Context(),
			database.CreateRefreshTokenParams{
				Token:     refreshTokenID,
				UserID:    user.ID,
				ExpiresAt: time.Now().Add(time.Second * time.Duration(accessTokenExpiresInSeconds)),
			},
		)
		if err != nil {
			writeErr(w, 500, fmt.Errorf("saving refresh token failed: %w", err))
			return
		}

		writeJson(w, 200, res{
			userResource: userResource{
				ID:          user.ID.String(),
				CreatedAt:   user.CreatedAt.Format(time.RFC3339),
				UpdatedAt:   user.UpdatedAt.Format(time.RFC3339),
				Email:       user.Email,
				IsChirpyRed: user.IsChirpyRed,
			},
			Token:        token,
			RefreshToken: refreshToken.Token,
		})
	})
}

func handleRefresh(cfg *apiConfig) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		type res struct {
			Token string `json:"token"`
		}

		bearerToken, err := auth.GetBearerToken(r.Header)
		if err != nil {
			writeErr(w, 401, fmt.Errorf("bearer token not found: %w", err))
			return
		}

		refreshToken, err := cfg.db.GetRefreshToken(r.Context(), bearerToken)
		if err != nil {
			writeErr(w, 401, fmt.Errorf("error getting refresh token: %w", err))
			return
		}

		if refreshToken.ExpiresAt.Before(time.Now()) || refreshToken.RevokedAt.Valid {
			writeErr(w, 401, errors.New("refresh token no longer valid"))
			return
		}

		user, err := cfg.db.GetUserFromRefreshToken(r.Context(), refreshToken.Token)
		if err != nil {
			writeErr(w, 401, fmt.Errorf("error getting user from refresh token: %w", err))
			return
		}

		token, err := auth.MakeJWT(user.ID, cfg.jwtSecret, time.Second*time.Duration(accessTokenExpiresInSeconds))
		if err != nil {
			writeErr(w, 401, fmt.Errorf("making JWT token failed: %w", err))
			return
		}

		writeJson(w, 200, res{
			Token: token,
		})
	})
}

func handleRevoke(cfg *apiConfig) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearerToken, err := auth.GetBearerToken(r.Header)
		if err != nil {
			writeErr(w, 401, fmt.Errorf("bearer token not found: %w", err))
			return
		}

		refreshToken, err := cfg.db.GetRefreshToken(r.Context(), bearerToken)
		if err != nil || refreshToken.ExpiresAt.Before(time.Now()) {
			writeErr(w, 401, errors.New("invalid bearer token"))
			return
		}

		if _, err = cfg.db.RevokeRefreshToken(r.Context(), bearerToken); err != nil {
			writeErr(w, 500, fmt.Errorf("error invalidating refresh token: %w", err))
			return
		}

		w.WriteHeader(204)
	})
}

func handleGetChirp(cfg *apiConfig) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		type res chirpResource

		chirpID := r.PathValue("chirpID")

		chirpUUID, err := uuid.Parse(chirpID)
		if err != nil {
			writeErr(w, 400, fmt.Errorf("invalid UUID: %w", err))
			return
		}

		chirp, err := cfg.db.GetChirp(r.Context(), chirpUUID)
		if err != nil {
			if err == sql.ErrNoRows {
				writeErr(w, 404, errors.New("chirp not found"))
			} else {
				writeErr(w, 500, fmt.Errorf("error fetching chirp: %w", err))
			}
			return
		}

		writeJson(w, 200, res{
			ID:        chirp.ID.String(),
			CreatedAt: chirp.CreatedAt.Format(time.RFC3339),
			UpdatedAt: chirp.UpdatedAt.Format(time.RFC3339),
			Body:      chirp.Body,
			UserID:    chirp.UserID.String(),
		})
	})
}

func handleGetChirps(cfg *apiConfig) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		type res []chirpResource

		authorID := r.URL.Query().Get("author_id")

		var chirps []database.Chirp

		if authorID == "" {
			var err error
			chirps, err = cfg.db.GetAllChirps(r.Context())
			if err != nil {
				writeErr(w, 500, fmt.Errorf("error fetching chirps: %w", err))
				return
			}
		} else {
			authorUUID, err := uuid.Parse(authorID)
			if err != nil {
				writeErr(w, 400, fmt.Errorf("invalid author UUID: %w", err))
				return
			}

			if _, err := cfg.db.GetUserByID(r.Context(), authorUUID); err != nil {
				if err == sql.ErrNoRows {
					writeErr(w, 404, errors.New("author not found"))
				} else {
					writeErr(w, 500, fmt.Errorf("error fetching user: %w", err))
				}
				return
			}

			chirps, err = cfg.db.GetChirpsByUser(r.Context(), authorUUID)
			if err != nil {
				writeErr(w, 500, fmt.Errorf("error fetching chirps: %w", err))
				return
			}
		}

		resBody := res{}

		sortQuery := r.URL.Query().Get("sort")
		if sortQuery == "desc" {
			sort.Slice(chirps, func(i, j int) bool {
				return chirps[i].CreatedAt.After(chirps[j].CreatedAt)
			})
		}

		for _, chirp := range chirps {
			resBody = append(resBody, chirpResource{
				ID:        chirp.ID.String(),
				CreatedAt: chirp.CreatedAt.Format(time.RFC3339),
				UpdatedAt: chirp.UpdatedAt.Format(time.RFC3339),
				Body:      chirp.Body,
				UserID:    chirp.UserID.String(),
			})
		}

		writeJson(w, 200, resBody)
	})
}

func loggedInMiddleware(cfg *apiConfig, handler UserHandlerFunc) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearerToken, err := auth.GetBearerToken(r.Header)
		if err != nil {
			writeErr(w, 401, fmt.Errorf("bearer token not found: %w", err))
			return
		}

		id, err := auth.ValidateJWT(bearerToken, cfg.jwtSecret)
		if err != nil {
			writeErr(w, 401, fmt.Errorf("invalid bearer token: %w", err))
			return
		}

		handler(w, r, id)
	})
}

type UserHandlerFunc func(w http.ResponseWriter, r *http.Request, userID uuid.UUID)

func handleCreateChirp(cfg *apiConfig) UserHandlerFunc {
	return UserHandlerFunc(func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
		type req struct {
			Body string `json:"body"`
		}
		type res chirpResource

		var params req
		if err := readJson(w, r, &params); err != nil {
			return
		}

		const maxLength = 140

		if len(params.Body) > maxLength {
			writeErr(w, 400, fmt.Errorf("length of chirp must be %d characters or less", maxLength))
			return
		}

		cleanedBody := cleanText(params.Body)

		chirp, err := cfg.db.CreateChirp(r.Context(), database.CreateChirpParams{
			Body:   cleanedBody,
			UserID: userID,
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

func handleDeleteChirp(cfg *apiConfig) UserHandlerFunc {
	return UserHandlerFunc(func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
		chirpID := r.PathValue("chirpID")

		chirpUUID, err := uuid.Parse(chirpID)
		if err != nil {
			writeErr(w, 400, fmt.Errorf("invalid UUID: %w", err))
			return
		}

		chirp, err := cfg.db.GetChirp(r.Context(), chirpUUID)
		if err != nil {
			if err == sql.ErrNoRows {
				writeErr(w, 404, errors.New("chirp not found"))
			} else {
				writeErr(w, 500, fmt.Errorf("error fetching chirp: %w", err))
			}
			return
		}

		if chirp.UserID.String() != userID.String() {
			writeErr(w, 403, errors.New("author of chirp is a different user"))
			return
		}

		if err := cfg.db.DeleteChirp(r.Context(), chirp.ID); err != nil {
			writeErr(w, 500, fmt.Errorf("error deleting chirp: %w", err))
			return
		}

		w.WriteHeader(204)
	})
}

func handleUpdateUser(cfg *apiConfig) UserHandlerFunc {
	return UserHandlerFunc(func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
		type req struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		type res userResource

		var params req
		if err := readJson(w, r, &params); err != nil {
			return
		}

		if !isEmail(params.Email) {
			writeErr(w, 400, errors.New("invalid email address"))
			return
		}

		hashedPassword, err := auth.HashPassword(params.Password)
		if err != nil {
			writeErr(w, 400, fmt.Errorf("password invalid: %w", err))
			return
		}

		user, err := cfg.db.UpdateUserEmailAndPassword(r.Context(),
			database.UpdateUserEmailAndPasswordParams{
				ID:             userID,
				Email:          params.Email,
				HashedPassword: hashedPassword,
			})
		if err != nil {
			writeErr(w, 500, fmt.Errorf("error updating user: %w", err))
			return
		}

		writeJson(w, 200, res{
			ID:          user.ID.String(),
			CreatedAt:   user.CreatedAt.Format(time.RFC3339),
			UpdatedAt:   user.UpdatedAt.Format(time.RFC3339),
			Email:       user.Email,
			IsChirpyRed: user.IsChirpyRed,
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

type apiConfig struct {
	fileserverHits atomic.Int32
	db             *database.Queries
	jwtSecret      string
	polkaKey       string
}

func middlewareMetricsInc(cfg *apiConfig, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func handleMetrics(cfg *apiConfig) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	})
}

func handleReset(cfg *apiConfig) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	})
}

func handlePolkaWebhook(cfg *apiConfig) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		type req struct {
			Event string `json:"event"`
			Data  struct {
				UserID string `json:"user_id"`
			} `json:"data"`
		}

		polkaKey, err := auth.GetAPIKey(r.Header)
		if err != nil || polkaKey != cfg.polkaKey {
			writeErr(w, 401, errors.New("invalid API key"))
			return
		}

		var params req
		if err := readJson(w, r, &params); err != nil {
			return
		}

		if params.Event != "user.upgraded" {
			w.WriteHeader(204)
			return
		}

		userID, err := uuid.Parse(params.Data.UserID)
		if err != nil {
			writeErr(w, 400, fmt.Errorf("invalid UUID: %w", err))
			return
		}

		if _, err := cfg.db.GetUserByID(r.Context(), userID); err != nil {
			if err == sql.ErrNoRows {
				writeErr(w, 404, errors.New("user not found"))
			} else {
				writeErr(w, 500, fmt.Errorf("error fetching user: %w", err))
			}
			return
		}

		if _, err := cfg.db.UpgradeUserToChirpyRed(r.Context(), userID); err != nil {
			writeErr(w, 500, fmt.Errorf("error upgrading user to Chirpy Red: %w", err))
			return
		}

		w.WriteHeader(204)
	})
}
