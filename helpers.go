package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
)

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

// --- Helpers ---

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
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

// validateEmail checks for a valid email format using a regex.
var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

func validateEmail(email string) error {
	if !emailRegex.MatchString(strings.TrimSpace(email)) {
		return fmt.Errorf("invalid email address format")
	}
	return nil
}

// validatePassword enforces strong password rules:
//   - At least 8 characters
//   - At least one uppercase letter
//   - At least one lowercase letter
//   - At least one digit
//   - At least one special character
func validatePassword(password string) error {
	var (
		hasUpper   = regexp.MustCompile(`[A-Z]`).MatchString
		hasLower   = regexp.MustCompile(`[a-z]`).MatchString
		hasDigit   = regexp.MustCompile(`[0-9]`).MatchString
		hasSpecial = regexp.MustCompile(`[!@#$%^&*()_+\-=\[\]{};':"\\|,.<>\/?]`).MatchString
	)

	switch {
	case len(password) < 8:
		return fmt.Errorf("password must be at least 8 characters long")
	case !hasUpper(password):
		return fmt.Errorf("password must contain at least one uppercase letter")
	case !hasLower(password):
		return fmt.Errorf("password must contain at least one lowercase letter")
	case !hasDigit(password):
		return fmt.Errorf("password must contain at least one digit")
	case !hasSpecial(password):
		return fmt.Errorf("password must contain at least one special character (!@#$%%^&*...)")
	}

	return nil
}

// checkUserUnique verifies if an email or display name is already taken.
func checkUserUnique(ctx context.Context, db *sql.DB, email, displayName, excludeUserID string) error {
	var existingID string

	// Check email
	queryEmail := `SELECT id::text FROM users WHERE email = $1`
	argsEmail := []any{email}
	if excludeUserID != "" {
		queryEmail += ` AND id != $2`
		argsEmail = append(argsEmail, excludeUserID)
	}
	err := db.QueryRowContext(ctx, queryEmail, argsEmail...).Scan(&existingID)
	if err == nil {
		return fmt.Errorf("email is already taken")
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	// Check display name
	queryDN := `SELECT id::text FROM users WHERE "display_name" = $1`
	argsDN := []any{displayName}
	if excludeUserID != "" {
		queryDN += ` AND id != $2`
		argsDN = append(argsDN, excludeUserID)
	}
	err = db.QueryRowContext(ctx, queryDN, argsDN...).Scan(&existingID)
	if err == nil {
		return fmt.Errorf("display name is already taken")
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	return nil
}
