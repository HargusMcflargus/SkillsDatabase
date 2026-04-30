package main

import (
	"database/sql"
	"fmt"
	"log"
	"time"
)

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
    	"display_name" TEXT UNIQUE NOT NULL,
			password_hash TEXT,
			created_at TIMESTAMPTZ DEFAULT NOW()
		);
		CREATE TABLE IF NOT EXISTS skills (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			name TEXT UNIQUE NOT NULL,
			created_at TIMESTAMPTZ DEFAULT NOW()
		);
		CREATE TABLE IF NOT EXISTS "version" (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ DEFAULT NOW()
		);
		CREATE TABLE IF NOT EXISTS user_skill (
			user_id UUID NOT NULL,
			skill_id UUID NOT NULL,
			version BIGINT NOT NULL,
			proficiency SMALLINT CHECK (proficiency BETWEEN 1 AND 5),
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
		DO $$
		BEGIN
			IF NOT EXISTS (
				SELECT 1
				FROM pg_constraint
				WHERE conname = 'user_skill_user_skill_version_unique'
			) THEN
				ALTER TABLE user_skill
				ADD CONSTRAINT user_skill_user_skill_version_unique
				UNIQUE (user_id, skill_id, version);
			END IF;
		END $$;
		-- Drop old primary key constraints that conflict with versioning
		DO $$
		BEGIN
			ALTER TABLE user_skill DROP CONSTRAINT IF EXISTS "userSkill_pkey";
			ALTER TABLE user_skill DROP CONSTRAINT IF EXISTS user_skill_pkey;
		END $$;
	`)
	return err
}
