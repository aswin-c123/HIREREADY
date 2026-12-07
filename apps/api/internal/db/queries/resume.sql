-- name: ResumeCreate :one
INSERT INTO resumes (user_id, name, file, mime, body, doc, lost) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id, created_at;

-- name: ResumeCount :one
SELECT count(*) FROM resumes WHERE user_id = $1;

-- name: ResumeList :many
SELECT id, name, created_at, (file IS NOT NULL)::bool AS has_file FROM resumes WHERE user_id = $1 ORDER BY created_at DESC;

-- name: ResumeGet :one
SELECT id, name, doc, lost FROM resumes WHERE id = $1 AND user_id = $2;

-- name: ResumeFile :one
SELECT name, mime, file FROM resumes WHERE id = $1 AND user_id = $2 AND file IS NOT NULL;

-- name: ResumeDelete :execrows
DELETE FROM resumes WHERE id = $1 AND user_id = $2;

-- name: CheckCreate :one
INSERT INTO resume_checks (user_id, resume_id, role_title, jd_text, keywords, report, suggestions, pending, units, score_original, score_now)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10) RETURNING id;

-- name: CheckCount :one
SELECT count(*) FROM resume_checks WHERE user_id = $1;

-- name: CheckList :many
SELECT c.id, c.resume_id, r.name AS resume_name, c.role_title, c.score_original, c.score_now, c.status, c.created_at
FROM resume_checks c JOIN resumes r ON r.id = c.resume_id
WHERE c.user_id = $1 ORDER BY c.created_at DESC;

-- name: CheckGet :one
SELECT sqlc.embed(c), r.name AS resume_name, r.doc, r.lost
FROM resume_checks c JOIN resumes r ON r.id = c.resume_id
WHERE c.id = $1 AND c.user_id = $2;

-- name: CheckSetChoices :exec
UPDATE resume_checks SET choices = $3, score_now = $4, updated_at = now() WHERE id = $1 AND user_id = $2;

-- name: CheckRetry :execrows
UPDATE resume_checks SET pending = failed, failed = '[]', status = 'writing', attempts = 0, run_after = now(), updated_at = now()
WHERE id = $1 AND user_id = $2 AND status = 'offline';

-- name: CheckDelete :execrows
DELETE FROM resume_checks WHERE id = $1 AND user_id = $2;

-- name: CheckClaim :one
UPDATE resume_checks SET locked_at = now()
WHERE id = (
    SELECT w.id FROM resume_checks w
    WHERE w.status = 'writing' AND w.run_after <= now() AND (w.locked_at IS NULL OR w.locked_at < now() - interval '3 minutes')
    ORDER BY w.created_at FOR UPDATE SKIP LOCKED LIMIT 1
)
RETURNING id, user_id;

-- name: CheckProgress :exec
UPDATE resume_checks SET suggestions = $2, pending = $3, failed = $4, status = $5, attempts = $6,
    run_after = now() + make_interval(secs => sqlc.arg(delay_seconds)::int), locked_at = NULL, updated_at = now()
WHERE id = $1;
