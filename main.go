package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
)

type ctxKey string

const ctxKeyUserID ctxKey = "userID"

func userIDFromContext(ctx context.Context) (string, bool) {
	v := ctx.Value(ctxKeyUserID)
	s, ok := v.(string)
	return s, ok && s != ""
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
	// Template REnderer
	tr, err := newTemplateRenderer()
	if err != nil {
		return nil, fmt.Errorf("templates: %w", err)
	}
	secret := envOrDefault("JWT_SECRET", "super-secret-key-change-me")
	return &App{
		db:        db,
		jwtSecret: []byte(secret),
		tmpl:      tr,
	}, nil
}

// routes defines all paths in one place
func (a *App) routes() http.Handler {
	mux := http.NewServeMux()

	// UI
	static := http.StripPrefix("/static/", http.FileServer(http.Dir("static")))
	mux.Handle("GET /static/", static)
	mux.Handle("HEAD /static/", static)
	mux.HandleFunc("GET /", a.handleHome)
	mux.HandleFunc("GET /skills", a.handleSkillsPage)
	mux.HandleFunc("GET /skills/", a.authMiddlewareUI(a.handleSkillUsersPage))
	mux.HandleFunc("GET /versions/", a.authMiddlewareUI(a.handleVersionDashboardPage))
	mux.HandleFunc("GET /login", a.handleLoginPage)
	mux.HandleFunc("GET /signup", a.handleSignupPage)
	mux.HandleFunc("GET /profile", a.authMiddlewareUI(a.handleProfilePage))
	mux.HandleFunc("POST /logout", a.handleLogout)

	// Health Check
	mux.HandleFunc("GET /api/health", a.handleHealth)

	// Public dashboard endpoints (client-facing Home)
	mux.HandleFunc("GET /api/dashboard/summary", a.handleDashboardSummary)
	mux.HandleFunc("GET /api/dashboard/top-skills", a.handleDashboardTopSkills)
	mux.HandleFunc("GET /api/dashboard/top-proficiency-skills", a.handleDashboardTopProficiencySkills)
	mux.HandleFunc("GET /api/dashboard/proficiency-dist", a.handleDashboardProficiencyDist)
	mux.HandleFunc("GET /api/dashboard/version-timeline", a.handleDashboardVersionTimeline)
	mux.HandleFunc("GET /api/dashboard/", a.handleVersionDashboardData)

	// Auth
	mux.HandleFunc("POST /api/login", a.handleLogin)
	mux.HandleFunc("POST /api/user-skill", a.authMiddleware(a.handleUserSkillUpsert))
	mux.HandleFunc("GET /api/user-skill", a.authMiddleware(a.handleUserSkillListForLatestVersion))
	mux.HandleFunc("GET /api/me", a.authMiddleware(a.handleMeGet))
	mux.HandleFunc("PUT /api/me", a.authMiddleware(a.handleMeUpdate))

	// User Management (Protected)
	mux.HandleFunc("POST /api/users", a.handleUsersCreate)
	mux.HandleFunc("GET /api/users", a.authMiddleware(a.handleUsersList))
	mux.HandleFunc("GET /api/users/", a.authMiddleware(a.routeUsers)) // handles /{id} and /{id}/skills
	mux.HandleFunc("PUT /api/users/", a.authMiddleware(a.handleUserUpdate))

	// Skills Management (Protected)
	mux.HandleFunc("GET /api/skills", a.authMiddleware(a.handleSkillsList))
	mux.HandleFunc("POST /api/skills", a.authMiddleware(a.handleSkillsCreate))
	mux.HandleFunc("GET /api/skills/", a.authMiddleware(a.routeSkills)) // handles /{id} and /{id}/users
	mux.HandleFunc("PUT /api/skills/", a.authMiddleware(a.handleSkillUpdate))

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

func (a *App) handleHome(w http.ResponseWriter, r *http.Request) {
	a.tmpl.render(w, "home.html", PageData{
		ActiveNav: "home",
		Data: map[string]any{
			"Title": "Welcome",
		},
	})
}

func (a *App) handleSkillsPage(w http.ResponseWriter, r *http.Request) {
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

	var prevURL, nextURL string
	if offset > 0 {
		prev := offset - limit
		if prev < 0 {
			prev = 0
		}
		prevURL = fmt.Sprintf("/skills?limit=%d&offset=%d", limit, prev)
	}
	if int64(len(skills)) == limit {
		nextURL = fmt.Sprintf("/skills?limit=%d&offset=%d", limit, offset+limit)
	}

	a.tmpl.render(w, "skills.html", PageData{
		ActiveNav: "skills",
		Data: SkillsPageData{
			Skills:  skills,
			Limit:   limit,
			Offset:  offset,
			PrevURL: prevURL,
			NextURL: nextURL,
		},
	})
}

func (a *App) handleSkillUsersPage(w http.ResponseWriter, r *http.Request) {
	skillID, err := resourceIDFromPath(r.URL.Path, "/skills/")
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

	// Get skill name
	var s Skill
	err = a.db.QueryRowContext(ctx, queryGetSkillByID, skillID).Scan(&s.ID, &s.Name, &s.CreatedAt)
	if err == sql.ErrNoRows {
		http.Error(w, "skill not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		fmt.Println(err)
		return
	}
	skillName := s.Name

	// Get latest version ID for fallback and general info
	var latestVersion int64
	err = a.db.QueryRowContext(ctx, queryLatestVersionID).Scan(&latestVersion)
	if err != nil || latestVersion == 0 {
		// No data yet, render empty page
		a.tmpl.render(w, "skill-users.html", PageData{
			ActiveNav: "home",
			Data: map[string]any{
				"SkillName":      skillName,
				"Users":          []UserSkill{},
				"CurrentVersion": 0,
			},
		})
		return
	}

	// Parse requested version or default to latest
	var version int64
	if vStr := r.URL.Query().Get("version"); vStr != "" {
		v, err := strconv.ParseInt(vStr, 10, 64)
		if err == nil {
			version = v
		} else {
			version = latestVersion
		}
	} else {
		version = latestVersion
	}

	// Get all versions for the dropdown
	rowsVers, err := a.db.QueryContext(ctx, queryAllVersions)
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	defer rowsVers.Close()
	var allVersions []int64
	for rowsVers.Next() {
		var v int64
		if err := rowsVers.Scan(&v); err == nil {
			allVersions = append(allVersions, v)
		}
	}

	// Get users for this skill in the selected version, sorted by proficiency descending
	rows, err := a.db.QueryContext(ctx, queryListSkillUsersWithPrevProficiency, skillID, version, limit, offset)
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	users := make([]UserSkill, 0)
	for rows.Next() {
		var us UserSkill
		if err := rows.Scan(&us.UserID, &us.SkillID,
			&us.UserEmail, &us.DisplayName,
			&us.Proficiency, &us.PrevProficiency, &us.Version, &us.CreatedAt); err != nil {
			http.Error(w, "scan failed", http.StatusInternalServerError)
			return
		}
		users = append(users, us)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "rows error", http.StatusInternalServerError)
		return
	}

	var prevURL, nextURL string
	if offset > 0 {
		prev := offset - limit
		if prev < 0 {
			prev = 0
		}
		prevURL = fmt.Sprintf("/skills/%s?version=%d&limit=%d&offset=%d", skillID, version, limit, prev)
	}
	if int64(len(users)) == limit {
		nextURL = fmt.Sprintf("/skills/%s?version=%d&limit=%d&offset=%d", skillID, version, limit, offset+limit)
	}

	a.tmpl.render(w, "skill-users.html", PageData{
		ActiveNav: "home",
		Data: map[string]any{
			"SkillID":        skillID,
			"SkillName":      skillName,
			"Users":          users,
			"Versions":       allVersions,
			"CurrentVersion": version,
			"PrevURL":        prevURL,
			"NextURL":        nextURL,
		},
	})
}

func (a *App) handleVersionDashboardPage(w http.ResponseWriter, r *http.Request) {
	versionStr, err := resourceIDFromPath(r.URL.Path, "/versions/")
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	a.tmpl.render(w, "version.html", PageData{
		ActiveNav: "",
		Data: map[string]any{
			"Version": versionStr,
		},
	})
}

func (a *App) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	a.tmpl.render(w, "login.html", PageData{
		ActiveNav: "",
	})
}

func (a *App) handleSignupPage(w http.ResponseWriter, r *http.Request) {
	a.tmpl.render(w, "signup.html", PageData{
		ActiveNav: "",
	})
}

func (a *App) handleProfilePage(w http.ResponseWriter, r *http.Request) {
	a.tmpl.render(w, "profile.html", PageData{
		ActiveNav: "",
	})
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	// Auth is stored in browser localStorage; we can't clear it server-side.
	// This endpoint exists so the POST doesn't 404 and JS can handle clearing.
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := a.db.Ping(); err != nil {
		http.Error(w, "database unreachable", http.StatusServiceUnavailable)
		return
	}
	fmt.Fprintln(w, "ok")
}

type dashboardTopSkill struct {
	SkillID   string `json:"skillId"`
	SkillName string `json:"skillName"`
	UserCount int64  `json:"userCount"`
}

type dashboardTopProficiencySkill struct {
	SkillID        string  `json:"skillId"`
	SkillName      string  `json:"skillName"`
	AvgProficiency float64 `json:"avgProficiency"`
}

func (a *App) handleDashboardSummary(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var latest int64
	if err := a.db.QueryRowContext(ctx, queryLatestVersionID).Scan(&latest); err != nil {
		http.Error(w, "version query failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"latestVersionId": latest,
	})
}

func (a *App) handleVersionDashboardData(w http.ResponseWriter, r *http.Request) {
	versionStr, err := resourceIDFromPath(r.URL.Path, "/api/dashboard/")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	version, err := strconv.ParseInt(versionStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid version ID", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	limit := 5

	// 1. Top skills for this version
	rowsTop, err := a.db.QueryContext(ctx, queryDashboardTopSkillsLatestVersion, version, limit)
	if err != nil {
		http.Error(w, "top skills query failed", http.StatusInternalServerError)
		return
	}
	defer rowsTop.Close()
	var topSkills []DashboardSkillCount
	for rowsTop.Next() {
		var s DashboardSkillCount
		if err := rowsTop.Scan(&s.SkillID, &s.SkillName, &s.UserCount); err != nil {
			http.Error(w, "scan failed", http.StatusInternalServerError)
			return
		}
		topSkills = append(topSkills, s)
	}

	// 2. Proficiency distribution for this version
	rowsDist, err := a.db.QueryContext(ctx, queryDashboardProficiencyDistLatestVersion, version)
	if err != nil {
		http.Error(w, "prof dist query failed", http.StatusInternalServerError)
		return
	}
	defer rowsDist.Close()
	dist := make(map[string]int64)
	for rowsDist.Next() {
		var prof int
		var count int64
		if err := rowsDist.Scan(&prof, &count); err != nil {
			http.Error(w, "scan failed", http.StatusInternalServerError)
			return
		}
		dist[strconv.Itoa(prof)] = count
	}

	// 3. Top proficiency for this version
	rowsProf, err := a.db.QueryContext(ctx, queryDashboardTopProficiencySkillsLatestVersion, version, limit)
	if err != nil {
		http.Error(w, "top prof query failed", http.StatusInternalServerError)
		return
	}
	defer rowsProf.Close()
	var topProf []DashboardSkillProficiency
	for rowsProf.Next() {
		var s DashboardSkillProficiency
		if err := rowsProf.Scan(&s.SkillID, &s.SkillName, &s.AvgProficiency); err != nil {
			http.Error(w, "scan failed", http.StatusInternalServerError)
			return
		}
		topProf = append(topProf, s)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"version":         version,
		"top_skills":      topSkills,
		"prof_dist":       dist,
		"top_proficiency": topProf,
	})
}

func (a *App) handleDashboardTopSkills(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var latest int64
	if err := a.db.QueryRowContext(ctx, queryLatestVersionID).Scan(&latest); err != nil {
		http.Error(w, "version query failed", http.StatusInternalServerError)
		return
	}

	limit := int64(10)
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			if n > 50 {
				n = 50
			}
			limit = n
		}
	}

	if latest == 0 {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode([]dashboardTopSkill{})
		return
	}

	rows, err := a.db.QueryContext(ctx, queryDashboardTopSkillsLatestVersion, latest, limit)
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	out := make([]dashboardTopSkill, 0)
	for rows.Next() {
		var row dashboardTopSkill
		if err := rows.Scan(&row.SkillID, &row.SkillName, &row.UserCount); err != nil {
			http.Error(w, "scan failed", http.StatusInternalServerError)
			return
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "rows error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

func (a *App) handleDashboardTopProficiencySkills(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var latest int64
	if err := a.db.QueryRowContext(ctx, queryLatestVersionID).Scan(&latest); err != nil {
		http.Error(w, "version query failed", http.StatusInternalServerError)
		return
	}

	limit := int64(10)
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			if n > 50 {
				n = 50
			}
			limit = n
		}
	}

	if latest == 0 {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode([]dashboardTopProficiencySkill{})
		return
	}

	rows, err := a.db.QueryContext(ctx, queryDashboardTopProficiencySkillsLatestVersion, latest, limit)
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	out := make([]dashboardTopProficiencySkill, 0)
	for rows.Next() {
		var row dashboardTopProficiencySkill
		if err := rows.Scan(&row.SkillID, &row.SkillName, &row.AvgProficiency); err != nil {
			http.Error(w, "scan failed", http.StatusInternalServerError)
			return
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "rows error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

func (a *App) handleDashboardProficiencyDist(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var latest int64
	if err := a.db.QueryRowContext(ctx, queryLatestVersionID).Scan(&latest); err != nil {
		http.Error(w, "version query failed", http.StatusInternalServerError)
		return
	}

	// Always return a stable shape { "1":0.. }.
	dist := map[string]int64{"1": 0, "2": 0, "3": 0, "4": 0, "5": 0}
	if latest == 0 {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"latestVersionId": latest,
			"dist":            dist,
		})
		return
	}

	rows, err := a.db.QueryContext(ctx, queryDashboardProficiencyDistLatestVersion, latest)
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var prof int
		var count int64
		if err := rows.Scan(&prof, &count); err != nil {
			http.Error(w, "scan failed", http.StatusInternalServerError)
			return
		}
		if prof >= 1 && prof <= 5 {
			dist[strconv.Itoa(prof)] = count
		}
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "rows error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"latestVersionId": latest,
		"dist":            dist,
	})
}

func (a *App) handleDashboardVersionTimeline(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	limit := int64(30)
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			if n > 200 {
				n = 200
			}
			limit = n
		}
	}

	type item struct {
		VersionID int64 `json:"versionId"`
		RowCount  int64 `json:"rowCount"`
	}

	rows, err := a.db.QueryContext(ctx, queryDashboardVersionTimeline, limit)
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	out := make([]item, 0)
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.VersionID, &it.RowCount); err != nil {
			http.Error(w, "scan failed", http.StatusInternalServerError)
			return
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "rows error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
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
		fmt.Println("Error getting user by email:", err)
		return
	}
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		fmt.Println("Error getting password:", err)
		return
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":   u.ID,
		"email": u.Email,
		"exp":   time.Now().Add(24 * time.Hour).Unix(),
	})

	tokenString, err := token.SignedString(a.jwtSecret)
	if err != nil {
		http.Error(w, "token generation failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(LoginResponse{Token: tokenString})
}

func (a *App) handleMeGet(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		http.Error(w, "User not found", http.StatusUnauthorized)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var u User
	err := a.db.QueryRowContext(ctx, queryGetUserByID, userID).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(u)
}

func (a *App) handleMeUpdate(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		http.Error(w, "missing user in context", http.StatusUnauthorized)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req UserUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.Email) == "" || strings.TrimSpace(req.DisplayName) == "" {
		http.Error(w, "`email` and `displayName` are required", http.StatusBadRequest)
		return
	}

	if err := validateEmail(req.Email); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.Password != "" {
		if err := validatePassword(req.Password); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	// Check unique constraints
	if err := checkUserUnique(ctx, a.db, req.Email, req.DisplayName, userID); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}

	var u User
	var err error

	if req.Password != "" {
		hash, errHash := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if errHash != nil {
			http.Error(w, "hashing failed", http.StatusInternalServerError)
			return
		}
		err = a.db.QueryRowContext(ctx, queryUpdateUserWithPassword, req.Email, req.DisplayName, string(hash), userID).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	} else {
		err = a.db.QueryRowContext(ctx, queryUpdateUser, req.Email, req.DisplayName, userID).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	}

	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "update failed", http.StatusInternalServerError)
		return
	}

	// Generate a new token since email might have changed
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":   u.ID,
		"email": u.Email,
		"exp":   time.Now().Add(24 * time.Hour).Unix(),
	})

	tokenString, err := token.SignedString(a.jwtSecret)
	if err != nil {
		http.Error(w, "token generation failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(MeUpdateResponse{
		User:  u,
		Token: tokenString,
	})
}

func (a *App) authMiddlewareUI(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// To truly block public access to /, we need a session or cookie.
		// Since the current app uses LocalStorage, the server can't see the token on initial GET.
		// However, we can check for a 'session' cookie if we want to be strict.
		// For now, let's stick to the client-side guard in main.js as requested,
		// but we can add a simple check here if needed.
		next(w, r)
	}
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

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			http.Error(w, "invalid token claims", http.StatusUnauthorized)
			return
		}
		subAny, ok := claims["sub"]
		if !ok {
			http.Error(w, "missing token subject", http.StatusUnauthorized)
			return
		}
		userID, ok := subAny.(string)
		if !ok || strings.TrimSpace(userID) == "" {
			http.Error(w, "invalid token subject", http.StatusUnauthorized)
			return
		}

		ctx := context.WithValue(r.Context(), ctxKeyUserID, userID)
		r = r.WithContext(ctx)

		next(w, r)
	}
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

	var req UserCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}

	// Required field presence check
	if strings.TrimSpace(req.Email) == "" || strings.TrimSpace(req.DisplayName) == "" || strings.TrimSpace(req.Password) == "" {
		http.Error(w, "`email`, `displayName`, and `password` are required", http.StatusBadRequest)
		return
	}

	// Email format validation
	if err := validateEmail(req.Email); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Strong password validation
	if err := validatePassword(req.Password); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "hashing failed", http.StatusInternalServerError)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	// Check unique constraints
	if err := checkUserUnique(ctx, a.db, req.Email, req.DisplayName, ""); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}

	var u User
	err = a.db.QueryRowContext(ctx, queryInsertUser, req.Email, req.DisplayName, string(hash)).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	if err != nil {
		http.Error(w, "Encountered an exception", http.StatusInternalServerError)
		fmt.Println("Error inserting user:", err)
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

	var req UserCreateRequest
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
	err = a.db.QueryRowContext(ctx, queryUpdateUser, req.Email, req.DisplayName, id).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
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

	var req SkillUpsertRequest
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
		http.Error(w, "Encountered an exception", http.StatusInternalServerError)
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

	var req SkillUpsertRequest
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

func (a *App) handleUserSkillUpsert(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		http.Error(w, "missing user in context", http.StatusUnauthorized)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req userSkillUpsertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	req.SkillID = strings.TrimSpace(req.SkillID)
	if req.SkillID == "" {
		http.Error(w, "`skillId` is required", http.StatusBadRequest)
		return
	}
	if req.Proficiency < 1 || req.Proficiency > 5 {
		http.Error(w, "`proficiency` must be between 1 and 5", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		http.Error(w, "tx begin failed", http.StatusInternalServerError)
		return
	}
	defer func() { _ = tx.Rollback() }()

	var latest int64
	if err := tx.QueryRowContext(ctx, queryLatestVersionID).Scan(&latest); err != nil {
		http.Error(w, "version query failed", http.StatusInternalServerError)
		return
	}
	if latest == 0 {
		if err := tx.QueryRowContext(ctx, queryCreateVersion).Scan(&latest); err != nil {
			http.Error(w, "version create failed", http.StatusInternalServerError)
			return
		}
	}

	_, err = tx.ExecContext(ctx, queryUpsertUserSkill, userID, req.SkillID, latest, req.Proficiency)
	if err != nil {
		http.Error(w, "upsert failed", http.StatusInternalServerError)
		fmt.Println(err)
		return
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, "tx commit failed", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (a *App) handleUserSkillListForLatestVersion(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r.Context())
	if !ok {
		http.Error(w, "missing user in context", http.StatusUnauthorized)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var latest int64
	if err := a.db.QueryRowContext(ctx, queryLatestVersionID).Scan(&latest); err != nil {
		http.Error(w, "version query failed", http.StatusInternalServerError)
		return
	}
	if latest == 0 {
		// No versions yet -> no saved proficiencies
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"version": latest,
			"items":   map[string]int{},
		})
		return
	}

	rows, err := a.db.QueryContext(ctx, queryListUserSkillProficienciesByUserAndVersion, userID, latest)
	if err != nil {
		http.Error(w, "query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	items := make(map[string]int)
	for rows.Next() {
		var skillID string
		var prof sql.NullInt64
		if err := rows.Scan(&skillID, &prof); err != nil {
			http.Error(w, "scan failed", http.StatusInternalServerError)
			return
		}
		if prof.Valid {
			items[skillID] = int(prof.Int64)
		}
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "rows error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"version": latest,
		"items":   items,
	})
}
