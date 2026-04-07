package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
)

// App holds shared dependencies — easy to extend later
type App struct {
	db        *sql.DB
	jwtSecret []byte
}

type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

type Skill struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type UserSkill struct {
	UserID      string    `json:"user_id"`
	SkillID     string    `json:"skill_id"`
	SkillName   string    `json:"skill_name,omitempty"`   // populated on /users/{id}/skills
	UserEmail   string    `json:"user_email,omitempty"`   // populated on /skills/{id}/users
	DisplayName string    `json:"display_name,omitempty"` // populated on /skills/{id}/users
	Proficiency *int      `json:"proficiency"`
	Version     int64     `json:"version"`
	CreatedAt   time.Time `json:"created_at"`
}

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("no .env file, using environment variables")
	}

	app, err := newApp()
	if err != nil {
		log.Fatalf("init: %v", err)
	}
	defer app.db.Close()

	srv := &http.Server{
		Addr:              ":" + envOrDefault("PORT", "8080"),
		Handler:           app.routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("listening on http://localhost%s", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}

// newApp wires up all dependencies
func newApp() (*App, error) {
	db, err := initDB()
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	secret := envOrDefault("JWT_SECRET", "super-secret-key-change-me")
	return &App{
		db:        db,
		jwtSecret: []byte(secret),
	}, nil
}

// routes defines all paths in one place
func (a *App) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", a.handleIndex)
	mux.HandleFunc("GET /health", a.handleHealth)

	// Auth
	mux.HandleFunc("POST /login", a.handleLogin)

	// User Management (Protected)
	mux.HandleFunc("POST /users", a.handleUsersCreate)
	mux.HandleFunc("GET /users", a.authMiddleware(a.handleUsersList))
	mux.HandleFunc("GET /users/", a.authMiddleware(a.routeUsers)) // handles /{id} and /{id}/skills
	mux.HandleFunc("PUT /users/", a.authMiddleware(a.handleUserUpdate))

	// Skills Management (Protected)
	mux.HandleFunc("GET /skills", a.authMiddleware(a.handleSkillsList))
	mux.HandleFunc("POST /skills", a.authMiddleware(a.handleSkillsCreate))
	mux.HandleFunc("GET /skills/", a.authMiddleware(a.routeSkills)) // handles /{id} and /{id}/users
	mux.HandleFunc("PUT /skills/", a.authMiddleware(a.handleSkillUpdate))

	return mux
}

// Re-routing

func (a *App) routeUsers(w http.ResponseWriter, r *http.Request) {
	// /users/{id}/skills
	if strings.HasSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/skills") {
		a.handleUserSkillsList(w, r)
		return
	}
	// /users/{id}
	a.handleUserGet(w, r)
}

func (a *App) routeSkills(w http.ResponseWriter, r *http.Request) {
	// /skills/{id}/users
	if strings.HasSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/users") {
		a.handleSkillUsersList(w, r)
		return
	}
	// /skills/{id}
	a.handleSkillGet(w, r)
}

// --- Handlers ---

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintln(w, "SkillsDatabase is running.")
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := a.db.Ping(); err != nil {
		http.Error(w, "database unreachable", http.StatusServiceUnavailable)
		return
	}
	fmt.Fprintln(w, "ok")
}

// --- Auth Middleware & Handlers ---

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	Token string `json:"token"`
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var u User
	err := a.db.QueryRowContext(ctx, queryGetUserByEmail, req.Email).Scan(&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": u.ID,
		"exp": time.Now().Add(24 * time.Hour).Unix(),
	})

	tokenString, err := token.SignedString(a.jwtSecret)
	if err != nil {
		http.Error(w, "token generation failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(loginResponse{Token: tokenString})
}

func (a *App) authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, "missing Authorization header", http.StatusUnauthorized)
			return
		}

		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			http.Error(w, "invalid Authorization header format", http.StatusUnauthorized)
			return
		}

		tokenString := parts[1]
		token, err := jwt.Parse(tokenString, func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return a.jwtSecret, nil
		})

		if err != nil || !token.Valid {
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)
			return
		}

		next(w, r)
	}
}

type userCreateRequest struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

func (a *App) handleUsersList(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePagination(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	rows, err := a.db.QueryContext(ctx, queryListUsers, limit, offset)
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	users := make([]User, 0)
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt); err != nil {
			http.Error(w, "scan failed", http.StatusInternalServerError)
			return
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "rows error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(users)
}

func (a *App) handleUsersCreate(w http.ResponseWriter, r *http.Request) {
	// Prevent overly large payloads.
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req userCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Email) == "" || strings.TrimSpace(req.DisplayName) == "" || strings.TrimSpace(req.Password) == "" {
		http.Error(w, "`email`, `displayName`, and `password` are required", http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "hashing failed", http.StatusInternalServerError)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var u User
	err = a.db.QueryRowContext(ctx, queryInsertUser, req.Email, req.DisplayName, string(hash)).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	if err != nil {
		http.Error(w, "insert failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(u)
}

func (a *App) handleUserGet(w http.ResponseWriter, r *http.Request) {
	id, err := resourceIDFromPath(r.URL.Path, "/users/")
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var u User
	err = a.db.QueryRowContext(ctx, queryGetUserByID, id).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(u)
}

func (a *App) handleUserUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := resourceIDFromPath(r.URL.Path, "/users/")
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req userCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Email) == "" || strings.TrimSpace(req.DisplayName) == "" {
		http.Error(w, "`email` and `displayName` are required", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var u User
	err = a.db.QueryRowContext(ctx, `
		UPDATE users
		SET email = $1, "displayName" = $2
		WHERE id = $3
		RETURNING id::text, email, "displayName", created_at
	`, req.Email, req.DisplayName, id).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "update failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(u)
}

type skillUpsertRequest struct {
	Name string `json:"name"`
}

func (a *App) handleSkillsList(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePagination(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	rows, err := a.db.QueryContext(ctx, queryListSkills, limit, offset)
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	skills := make([]Skill, 0)
	for rows.Next() {
		var s Skill
		if err := rows.Scan(&s.ID, &s.Name, &s.CreatedAt); err != nil {
			http.Error(w, "scan failed", http.StatusInternalServerError)
			return
		}
		skills = append(skills, s)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "rows error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(skills)
}

func (a *App) handleSkillsCreate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req skillUpsertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		http.Error(w, "`name` is required", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var s Skill
	err := a.db.QueryRowContext(ctx, queryInsertSkill, req.Name).Scan(&s.ID, &s.Name, &s.CreatedAt)
	if err != nil {
		http.Error(w, "insert failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(s)
}

func (a *App) handleSkillGet(w http.ResponseWriter, r *http.Request) {
	id, err := resourceIDFromPath(r.URL.Path, "/skills/")
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var s Skill
	err = a.db.QueryRowContext(ctx, queryGetSkillByID, id).Scan(&s.ID, &s.Name, &s.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "skill not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(s)
}

func (a *App) handleSkillUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := resourceIDFromPath(r.URL.Path, "/skills/")
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req skillUpsertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		http.Error(w, "`name` is required", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var s Skill
	err = a.db.QueryRowContext(ctx, queryUpdateSkill, req.Name, id).Scan(&s.ID, &s.Name, &s.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "skill not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "update failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(s)
}

func (a *App) handleUserSkillsList(w http.ResponseWriter, r *http.Request) {
	// Extract user ID from /users/{id}/skills
	trimmed := strings.TrimSuffix(r.URL.Path, "/skills")
	userID, err := resourceIDFromPath(trimmed, "/users/")
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	limit, offset, err := parsePagination(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	// Resolve version: use provided or fall back to latest for this user
	version, err := resolveVersion(ctx, a.db, r, "user_skill", "user_id", userID)
	if err != nil {
		http.Error(w, "version resolution failed", http.StatusInternalServerError)
		return
	}

	rows, err := a.db.QueryContext(ctx, queryListUserSkills, userID, version, limit, offset)
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	results := make([]UserSkill, 0)
	for rows.Next() {
		var us UserSkill
		if err := rows.Scan(&us.UserID, &us.SkillID, &us.SkillName,
			&us.Proficiency, &us.Version, &us.CreatedAt); err != nil {
			http.Error(w, "scan failed", http.StatusInternalServerError)
			return
		}
		results = append(results, us)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "rows error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(results)
}

func (a *App) handleSkillUsersList(w http.ResponseWriter, r *http.Request) {
	// Extract skill ID from /skills/{id}/users
	trimmed := strings.TrimSuffix(r.URL.Path, "/users")
	skillID, err := resourceIDFromPath(trimmed, "/skills/")
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	limit, offset, err := parsePagination(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	version, err := resolveVersion(ctx, a.db, r, "user_skill", "skill_id", skillID)
	if err != nil {
		http.Error(w, "version resolution failed", http.StatusInternalServerError)
		return
	}

	rows, err := a.db.QueryContext(ctx, queryListSkillUsers, skillID, version, limit, offset)
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	results := make([]UserSkill, 0)
	for rows.Next() {
		var us UserSkill
		if err := rows.Scan(&us.UserID, &us.SkillID,
			&us.UserEmail, &us.DisplayName,
			&us.Proficiency, &us.Version, &us.CreatedAt); err != nil {
			http.Error(w, "scan failed", http.StatusInternalServerError)
			return
		}
		results = append(results, us)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "rows error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(results)
}

func resourceIDFromPath(path, prefix string) (string, error) {
	if !strings.HasPrefix(path, prefix) {
		return "", fmt.Errorf("invalid path")
	}
	id := strings.Trim(strings.TrimPrefix(path, prefix), "/")
	if id == "" {
		return "", fmt.Errorf("missing resource id")
	}
	return id, nil
}

func parsePagination(r *http.Request) (limit, offset int64, err error) {
	limit = 100
	offset = 0

	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return 0, 0, fmt.Errorf("invalid limit")
		}
		if n > 1000 {
			n = 1000
		}
		limit = n
	}

	if v := r.URL.Query().Get("offset"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return 0, 0, fmt.Errorf("invalid offset")
		}
		offset = n
	}

	return limit, offset, nil
}

// resolveVersion returns the requested version from ?version=, or the
// maximum version in the table for the given entity if not specified.
func resolveVersion(ctx context.Context, db *sql.DB, r *http.Request, table, col, id string) (int64, error) {
	if v := r.URL.Query().Get("version"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("invalid version")
		}
		return n, nil
	}
	// Default: latest version for this entity
	var latest int64
	err := db.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT COALESCE(MAX(version), 0) FROM %s WHERE %s = $1`, table, col),
		id,
	).Scan(&latest)
	return latest, err
}

// --- DB ---

func initDB() (*sql.DB, error) {
	dsn := envOrDefault("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/skillsdb?sslmode=disable")

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("sql.Open: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(1 * time.Minute)

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("db.Ping: %w", err)
	}

	// Ensure schema is up to date
	if err := migrateDB(db); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}

	log.Println("connected to postgres")
	return db, nil
}

func migrateDB(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS users (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			email TEXT UNIQUE NOT NULL,
			"display_name" TEXT NOT NULL,
			password_hash TEXT,
			created_at TIMESTAMPTZ DEFAULT NOW()
		);
		CREATE TABLE IF NOT EXISTS skills (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			name TEXT UNIQUE NOT NULL,
			created_at TIMESTAMPTZ DEFAULT NOW()
		);
		-- Add password_hash column if it doesn't exist (for existing users table)
		DO $$ 
		BEGIN 
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='users' AND column_name='password_hash') THEN
				ALTER TABLE users ADD COLUMN password_hash TEXT;
			END IF;
		END $$;
		DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='user_skill' AND column_name='proficiency') THEN
				ALTER TABLE user_skill ADD COLUMN proficiency SMALLINT CHECK (proficiency BETWEEN 1 AND 5);
			END IF;
		END $$;
	`)
	return err
}

// --- Helpers ---

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
