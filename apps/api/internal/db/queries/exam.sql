-- name: AptExamTemplates :many
SELECT id, slug, name, description, topic_slugs, question_count, duration_seconds, marks_correct, marks_wrong
FROM apt_exam_templates WHERE is_active AND module = $1 ORDER BY order_index;

-- name: AptExamTemplateBySlug :one
SELECT id, slug, name, description, topic_slugs, question_count, duration_seconds, marks_correct, marks_wrong
FROM apt_exam_templates WHERE slug = $1 AND is_active AND module = $2;

-- name: AptPickExamQuestions :many
-- Random active questions from the given topics (empty list = every live subject of the module).
SELECT q.id FROM apt_questions q
JOIN apt_topics t ON t.id = q.topic_id
JOIN apt_subjects s ON s.id = t.subject_id
WHERE q.status = 'active' AND s.is_live AND s.module = $3
  AND (cardinality($1::text[]) = 0 OR t.slug = ANY($1::text[]))
ORDER BY random()
LIMIT $2;

-- name: AptCreateExamAttempt :one
INSERT INTO apt_exam_attempts (user_id, template_id, title, question_ids, option_orders, duration_seconds,
                               marks_correct, marks_wrong, deadline_at, module)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now() + ($6::int * interval '1 second'), $9)
RETURNING id, started_at, deadline_at;

-- name: AptExamAttempt :one
SELECT id, user_id, template_id, module, title, status, question_ids, option_orders, duration_seconds,
       marks_correct, marks_wrong, started_at, deadline_at, finished_at, score, correct_count, wrong_count,
       skipped_count, now()::timestamptz AS server_now
FROM apt_exam_attempts WHERE id = $1 AND user_id = $2;

-- name: AptActiveExam :one
SELECT id, module FROM apt_exam_attempts WHERE user_id = $1 AND status = 'in_progress';

-- name: AptExamQuestions :many
-- Question bodies for an attempt, WITHOUT the answer key.
SELECT id, stem, options FROM apt_questions WHERE id = ANY($1::uuid[]);

-- name: AptExamQuestionsWithKey :many
SELECT id, topic_id, stem, options, correct_index, explanation FROM apt_questions WHERE id = ANY($1::uuid[]);

-- name: AptExamAnswers :many
SELECT question_id, chosen_index, flagged, time_ms, is_correct FROM apt_exam_answers WHERE attempt_id = $1;

-- name: AptSaveExamAnswer :execrows
-- Saves only while the exam is still running and before its deadline. Zero rows means "too late".
INSERT INTO apt_exam_answers (attempt_id, question_id, chosen_index, flagged, time_ms)
SELECT a.id, $2, $3, $4, $5 FROM apt_exam_attempts a
WHERE a.id = $1 AND a.user_id = $6 AND a.status = 'in_progress' AND a.deadline_at > now()
  AND $2 = ANY(a.question_ids)
ON CONFLICT (attempt_id, question_id) DO UPDATE
SET chosen_index = EXCLUDED.chosen_index, flagged = EXCLUDED.flagged,
    time_ms = LEAST(600000, apt_exam_answers.time_ms + EXCLUDED.time_ms), updated_at = now();

-- name: AptFinishExam :one
-- Compare-and-set: only one caller (submit or the expiry sweeper) can move it out of in_progress.
UPDATE apt_exam_attempts
SET status = $2, finished_at = now(), score = $3, correct_count = $4, wrong_count = $5, skipped_count = $6
WHERE id = $1 AND status = 'in_progress'
RETURNING id;

-- name: AptMarkExamAnswer :exec
UPDATE apt_exam_answers SET is_correct = $3 WHERE attempt_id = $1 AND question_id = $2;

-- name: AptExpiredExams :many
SELECT id, user_id FROM apt_exam_attempts
WHERE status = 'in_progress' AND deadline_at < now() - interval '5 seconds'
LIMIT 50;

-- name: AptExamAttemptByID :one
SELECT id, user_id, template_id, title, status, question_ids, marks_correct, marks_wrong FROM apt_exam_attempts WHERE id = $1;

-- name: AptExamHistory :many
SELECT id, title, status, started_at, finished_at, score, correct_count, wrong_count, skipped_count, template_id
FROM apt_exam_attempts WHERE user_id = $1 AND module = $2 ORDER BY started_at DESC LIMIT 20;

-- name: AptExamPercentile :one
-- Share of other finished attempts of the same template that scored lower. Shown only with 20+ attempts.
SELECT count(*)::int AS total,
       (count(*) FILTER (WHERE score < $2))::int AS below
FROM apt_exam_attempts WHERE template_id = $1 AND status <> 'in_progress' ;

-- name: AptExamTopicBreakdown :many
-- Counts every question in the exam, answered or not.
SELECT t.name, count(*)::int AS total,
       (count(*) FILTER (WHERE ea.is_correct))::int AS correct
FROM apt_exam_attempts a
CROSS JOIN LATERAL unnest(a.question_ids) AS u(qid)
JOIN apt_questions q ON q.id = u.qid
JOIN apt_topics t ON t.id = q.topic_id
LEFT JOIN apt_exam_answers ea ON ea.attempt_id = a.id AND ea.question_id = q.id
WHERE a.id = $1
GROUP BY t.name ORDER BY t.name;

-- name: AptBumpDailyExam :exec
INSERT INTO daily_activity (user_id, activity_date, exams_taken)
VALUES ($1, $2, 1)
ON CONFLICT (user_id, activity_date) DO UPDATE SET exams_taken = daily_activity.exams_taken + 1;
