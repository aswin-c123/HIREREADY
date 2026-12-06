-- name: InterviewCreate :one
INSERT INTO interviews (user_id, kind, mode, question_count, jd_text, resume_text)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id;

-- name: InterviewDiscardUnstarted :execrows
-- A new interview replaces an earlier plan that was never started.
DELETE FROM interviews WHERE user_id = $1 AND status IN ('planning', 'ready', 'failed');

-- name: InterviewGet :one
SELECT * FROM interviews WHERE id = $1 AND user_id = $2;

-- name: InterviewGetAny :one
SELECT * FROM interviews WHERE id = $1;

-- name: InterviewList :many
SELECT id, kind, mode, status, role_title, question_count, created_at, started_at, ended_at,
       COALESCE((report ->> 'overall')::float8, -1)::float8 AS overall
FROM interviews WHERE user_id = $1 ORDER BY created_at DESC LIMIT 50;

-- name: InterviewActiveForUser :one
SELECT id FROM interviews WHERE user_id = $1 AND status = 'active';

-- name: InterviewOpenForUser :one
-- the interview the user should go back to: running first, then one waiting to be started
SELECT id, status FROM interviews WHERE user_id = $1 AND status IN ('active', 'planning', 'ready')
ORDER BY (status = 'active') DESC, created_at DESC LIMIT 1;

-- name: InterviewCountActive :one
SELECT count(*) FROM interviews WHERE status = 'active' AND last_activity_at > now() - interval '10 minutes';

-- name: InterviewSetPlan :exec
UPDATE interviews
SET analysis = $2, topics = $3, warnings = $4, role_title = $5, status = 'ready', error = ''
WHERE id = $1 AND status = 'planning';

-- name: InterviewFail :exec
UPDATE interviews SET status = 'failed', error = $2 WHERE id = $1 AND status IN ('planning', 'ready');

-- name: InterviewSetEnabled :execrows
UPDATE interviews SET topics = $3, planned_seconds = $4 WHERE id = $1 AND user_id = $2 AND status = 'ready';

-- name: InterviewActivate :execrows
UPDATE interviews
SET status = 'active', started_at = now(), last_activity_at = now(), cur_idx = $2, planned_seconds = $3
WHERE id = $1 AND user_id = $4 AND status = 'ready';

-- name: InterviewTouch :exec
UPDATE interviews SET last_activity_at = now() WHERE id = $1;

-- name: InterviewSetCurrent :exec
UPDATE interviews SET cur_idx = $2, last_activity_at = now() WHERE id = $1;

-- name: InterviewFinish :execrows
-- Compare-and-set: only one caller (the last answer, the End button, or the sweeper) can end it.
UPDATE interviews SET status = 'finishing', ended_at = now(), last_activity_at = now()
WHERE id = $1 AND status = 'active';

-- name: InterviewSetReport :exec
UPDATE interviews SET report = $2, status = 'finished' WHERE id = $1 AND status = 'finishing';

-- name: InterviewDelete :execrows
DELETE FROM interviews WHERE id = $1 AND user_id = $2;

-- name: InterviewStale :many
SELECT id FROM interviews WHERE status = 'active' AND last_activity_at < now() - interval '10 minutes';

-- name: InterviewBank :many
-- Core CS questions that have a stored explanation, weakest topics first, to ask in spoken form.
SELECT q.id, t.name AS topic, q.stem, q.options, q.correct_index, q.explanation
FROM apt_questions q
JOIN apt_topics t ON t.id = q.topic_id
JOIN apt_subjects s ON s.id = t.subject_id
LEFT JOIN apt_user_topic_stats st ON st.topic_id = t.id AND st.user_id = $1
WHERE q.status = 'active' AND s.is_live AND s.module = 'corecs'
  AND length(q.explanation) BETWEEN 60 AND 700
  AND q.stem !~* '(following|which of these|which one|statement|above|below|true or false|all of the|none of the|except|not true)'
ORDER BY COALESCE(st.correct::float8 / NULLIF(st.answered, 0), 0.5) + random() * 0.4
LIMIT $2;

-- name: TurnInsert :one
INSERT INTO interview_turns (interview_id, seq, topic_idx, kind, question, flags)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, asked_at;

-- name: TurnLast :one
SELECT * FROM interview_turns WHERE interview_id = $1 ORDER BY seq DESC LIMIT 1;

-- name: TurnByID :one
SELECT * FROM interview_turns WHERE id = $1 AND interview_id = $2;

-- name: TurnsForInterview :many
SELECT * FROM interview_turns WHERE interview_id = $1 ORDER BY seq;

-- name: TurnsForTopic :many
SELECT * FROM interview_turns WHERE interview_id = $1 AND topic_idx = $2 ORDER BY seq;

-- name: TurnAnswer :execrows
-- Compare-and-set: a question can be answered once.
UPDATE interview_turns SET answer = $2, answer_ms = $3, answered_at = now() WHERE id = $1 AND answer IS NULL;

-- name: TurnNextAfter :one
SELECT id FROM interview_turns WHERE interview_id = $1 AND seq = $2;

-- name: EvalUpsert :exec
INSERT INTO interview_evals (interview_id, topic_idx, status, data)
VALUES ($1, $2, $3, $4)
ON CONFLICT (interview_id, topic_idx) DO UPDATE SET status = EXCLUDED.status, data = EXCLUDED.data, updated_at = now();

-- name: EvalsForInterview :many
SELECT topic_idx, status, data FROM interview_evals WHERE interview_id = $1 ORDER BY topic_idx;

-- name: JobEnqueue :exec
INSERT INTO interview_jobs (interview_id, kind, topic_idx, run_after)
VALUES ($1, $2, $3, now() + (sqlc.arg(delay_seconds)::int * interval '1 second'));

-- name: JobClaim :one
-- One due job. Jobs left "running" by a crashed worker are taken again after 3 minutes.
UPDATE interview_jobs SET status = 'running', locked_at = now(), attempts = attempts + 1
WHERE id = (
    SELECT id FROM interview_jobs
    WHERE (status = 'queued' AND run_after <= now()) OR (status = 'running' AND locked_at < now() - interval '3 minutes')
    ORDER BY (kind = 'plan') DESC, run_after, id
    FOR UPDATE SKIP LOCKED LIMIT 1
)
RETURNING *;

-- name: JobDone :exec
UPDATE interview_jobs SET status = 'done', locked_at = NULL WHERE id = $1;

-- name: JobRetry :exec
UPDATE interview_jobs SET status = 'queued', locked_at = NULL, last_error = $2, run_after = now() + (sqlc.arg(delay_seconds)::int * interval '1 second') WHERE id = $1;

-- name: JobFail :exec
UPDATE interview_jobs SET status = 'failed', locked_at = NULL, last_error = $2 WHERE id = $1;

-- name: JobPendingEvals :one
SELECT count(*) FROM interview_jobs WHERE interview_id = $1 AND kind = 'evaluate' AND status IN ('queued', 'running');

-- name: EventAdd :exec
INSERT INTO interview_events (interview_id, type, data) VALUES ($1, $2, $3);

-- name: EventsFor :many
SELECT id, at, type, data FROM interview_events WHERE interview_id = $1 ORDER BY id;
