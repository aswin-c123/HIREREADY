-- name: CreateUser :one
INSERT INTO users (email, name, password_hash, auth_provider)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE lower(email) = lower($1);

-- name: GetUser :one
SELECT * FROM users WHERE id = $1;

-- name: UpdateUserTimezone :exec
UPDATE users SET timezone = $2 WHERE id = $1;

-- name: SetStreak :exec
UPDATE users
SET current_streak = $2,
    longest_streak = GREATEST(longest_streak, $2),
    last_active_date = $3
WHERE id = $1;

-- name: BumpActivity :exec
INSERT INTO daily_activity (user_id, activity_date, problems_solved, submissions)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id, activity_date) DO UPDATE
SET problems_solved = daily_activity.problems_solved + EXCLUDED.problems_solved,
    submissions     = daily_activity.submissions + EXCLUDED.submissions;
