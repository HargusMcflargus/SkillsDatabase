// queries.go
package main

const (
	queryGetUserByEmail = `
        SELECT id::text, email, "displayName", password_hash, created_at
        FROM users
        WHERE email = $1`

	queryListUsers = `
        SELECT id::text, email, "displayName", created_at
        FROM users
        ORDER BY created_at DESC
        LIMIT $1 OFFSET $2`

	queryInsertUser = `
        INSERT INTO users (email, "displayName", password_hash)
        VALUES ($1, $2, $3)
        RETURNING id::text, email, "displayName", created_at`

	queryGetUserByID = `
        SELECT id::text, email, "displayName", created_at
        FROM users
        WHERE id = $1`

	queryUpdateUser = `
        UPDATE users
        SET email = $1, "displayName" = $2
        WHERE id = $3
        RETURNING id::text, email, "displayName", created_at`

	queryListSkills = `
        SELECT id::text, name, created_at
        FROM skills
        ORDER BY created_at DESC
        LIMIT $1 OFFSET $2`

	queryInsertSkill = `
        INSERT INTO skills (name)
        VALUES ($1)
        RETURNING id::text, name, created_at`

	queryGetSkillByID = `
        SELECT id::text, name, created_at
        FROM skills
        WHERE id = $1`

	queryUpdateSkill = `
        UPDATE skills
        SET name = $1
        WHERE id = $2
        RETURNING id::text, name, created_at`

	queryListUserSkills = `
        SELECT us.user_id::text, us.skill_id::text, s.name,
               us.proficiency, us.version, us.created_at
        FROM user_skill us
        JOIN skills s ON s.id = us.skill_id
        WHERE us.user_id = $1 AND us.version = $2
        ORDER BY us.created_at DESC
        LIMIT $3 OFFSET $4`

	queryListSkillUsers = `
        SELECT us.user_id::text, us.skill_id::text,
               u.email, u."displayName",
               us.proficiency, us.version, us.created_at
        FROM user_skill us
        JOIN users u ON u.id = us.user_id
        WHERE us.skill_id = $1 AND us.version = $2
        ORDER BY us.created_at DESC
        LIMIT $3 OFFSET $4`
)
