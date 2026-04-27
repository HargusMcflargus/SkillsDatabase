// queries.go
package main

const (
	queryGetUserByEmail = `
                SELECT id::text, email, "display_name", password_hash, created_at
                FROM users
                WHERE email = $1`

	queryListUsers = `
                SELECT id::text, email, "display_name", created_at
                FROM users
                ORDER BY created_at DESC
                LIMIT $1 OFFSET $2`

	queryInsertUser = `
                INSERT INTO users (email, "display_name", password_hash)
                VALUES ($1, $2, $3)
                RETURNING id::text, email, "display_name", created_at`

	queryGetUserByID = `
                SELECT id::text, email, "display_name", created_at
                FROM users
                WHERE id = $1`

	queryUpdateUser = `
                UPDATE users
                SET email = $1, "display_name" = $2
                WHERE id = $3
                RETURNING id::text, email, "display_name", created_at`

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
                u.email, u."display_name",
                us.proficiency, us.version, us.created_at
                FROM user_skill us
                JOIN users u ON u.id = us.user_id
                WHERE us.skill_id = $1 AND us.version = $2
                ORDER BY us.created_at DESC
                LIMIT $3 OFFSET $4`

	queryLatestVersionID = `
                SELECT COALESCE(MAX(id), 0) FROM "version"`

	queryCreateVersion = `
                INSERT INTO "version" DEFAULT VALUES
                RETURNING id`

	queryUpsertUserSkill = `
                INSERT INTO user_skill (user_id, skill_id, version, proficiency)
                VALUES ($1, $2, $3, $4)
                ON CONFLICT (user_id, skill_id, version)
                DO UPDATE SET proficiency = EXCLUDED.proficiency`

	queryListUserSkillProficienciesByUserAndVersion = `
                SELECT skill_id::text, proficiency
                FROM user_skill
                WHERE user_id = $1 AND version = $2`

	queryDashboardTopSkillsLatestVersion = `
                SELECT s.id::text, s.name, COUNT(DISTINCT us.user_id) AS user_count
                FROM user_skill us
                JOIN skills s ON s.id = us.skill_id
                WHERE us.version = $1
                GROUP BY s.id, s.name
                ORDER BY user_count DESC, s.name ASC
                LIMIT $2`

	queryDashboardProficiencyDistLatestVersion = `
                SELECT us.proficiency, COUNT(*) AS row_count
                FROM user_skill us
                WHERE us.version = $1 AND us.proficiency IS NOT NULL
                GROUP BY us.proficiency
                ORDER BY us.proficiency ASC`

	queryDashboardVersionTimeline = `
                SELECT us.version, COUNT(*) AS row_count
                FROM user_skill us
                GROUP BY us.version
                ORDER BY us.version DESC
                LIMIT $1`
)
