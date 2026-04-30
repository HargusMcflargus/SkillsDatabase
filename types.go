package main

import (
	"database/sql"
	"time"
)

// App holds shared dependencies — easy to extend later
type App struct {
	db        *sql.DB
	jwtSecret []byte
	tmpl      *TemplateRenderer
}

type Flash struct {
	Type    string // "success" | "error" | "info"
	Message string
}

// Template-visible user (keep separate from API User for safety/clarity)
type CurrentUser struct {
	Email string
}

type DashboardSkillCount struct {
	SkillID   string `json:"skillId"`
	SkillName string `json:"skillName"`
	UserCount int    `json:"userCount"`
}

type DashboardSkillProficiency struct {
	SkillID        string  `json:"skillId"`
	SkillName      string  `json:"skillName"`
	AvgProficiency float64 `json:"avgProficiency"`
}

type PageData struct {
	ActiveNav   string
	CurrentUser *CurrentUser
	Flash       *Flash
	Data        any
}

type UsersPageData struct {
	Users   []User
	Limit   int64
	Offset  int64
	PrevURL string
	NextURL string
}

type SkillsPageData struct {
	Skills  []Skill
	Limit   int64
	Offset  int64
	PrevURL string
	NextURL string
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
	UserID          string    `json:"user_id"`
	SkillID         string    `json:"skill_id"`
	SkillName       string    `json:"skill_name,omitempty"`   // populated on /users/{id}/skills
	UserEmail       string    `json:"user_email,omitempty"`   // populated on /skills/{id}/users
	DisplayName     string    `json:"display_name,omitempty"` // populated on /skills/{id}/users
	Proficiency     *int      `json:"proficiency"`
	PrevProficiency *int      `json:"prev_proficiency,omitempty"` // Previous version's proficiency
	Version         int64     `json:"version"`
	CreatedAt       time.Time `json:"created_at"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token string `json:"token"`
}

type UserCreateRequest struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

type UserUpdateRequest struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password,omitempty"` // optional
}

type MeUpdateResponse struct {
	User  User   `json:"user"`
	Token string `json:"token"`
}

type SkillUpsertRequest struct {
	Name string `json:"name"`
}

type userSkillUpsertRequest struct {
	SkillID     string `json:"skillId"`
	Proficiency int    `json:"proficiency"`
}
