-- name: AptSubjects :many
SELECT id, slug, name, order_index, is_live FROM apt_subjects WHERE module = $1 ORDER BY order_index;

-- name: AptTopicsWithStats :many
-- Active question count per topic plus this user's practice stats.
SELECT t.id, t.slug, t.name, t.note, t.note_source, t.note_url, t.note_license, s.slug AS subject_slug,
       (SELECT count(*) FROM apt_questions q WHERE q.topic_id = t.id AND q.status = 'active')::int AS question_count,
       COALESCE(st.answered, 0)::int AS answered,
       COALESCE(st.correct, 0)::int AS correct
FROM apt_topics t
JOIN apt_subjects s ON s.id = t.subject_id
LEFT JOIN apt_user_topic_stats st ON st.topic_id = t.id AND st.user_id = $1
WHERE s.module = $2
ORDER BY s.order_index, t.order_index;

-- name: AptTopicBySlug :one
SELECT t.id, t.slug, t.name, t.note, t.note_source, t.note_url, t.note_license, s.is_live
FROM apt_topics t JOIN apt_subjects s ON s.id = t.subject_id
WHERE t.slug = $1 AND s.module = $2;

-- name: AptNextPracticeQuestion :one
-- Prefers questions this user has not answered yet, then the one answered longest ago.
SELECT q.id, q.stem, q.options, q.difficulty
FROM apt_questions q
WHERE q.topic_id = $1 AND q.status = 'active'
ORDER BY (SELECT max(a.created_at) FROM apt_practice_answers a WHERE a.user_id = $2 AND a.question_id = q.id) NULLS FIRST,
         random()
LIMIT 1;

-- name: AptQuestionByID :one
SELECT id, topic_id, stem, options, correct_index, explanation, difficulty, status
FROM apt_questions WHERE id = $1;

-- name: AptInsertPracticeAnswer :exec
INSERT INTO apt_practice_answers (user_id, question_id, chosen_index, is_correct, time_ms)
VALUES ($1, $2, $3, $4, $5);

-- name: AptBumpTopicStats :exec
INSERT INTO apt_user_topic_stats (user_id, topic_id, answered, correct)
VALUES ($1, $2, 1, $3)
ON CONFLICT (user_id, topic_id) DO UPDATE
SET answered = apt_user_topic_stats.answered + 1,
    correct = apt_user_topic_stats.correct + EXCLUDED.correct,
    updated_at = now();

-- name: AptBumpQuestionCounters :exec
UPDATE apt_questions SET attempts = attempts + 1, correct_count = correct_count + $2 WHERE id = $1;

-- name: AptInsertReport :one
-- Returns the new report id, or no row when this user already reported the question.
INSERT INTO apt_question_reports (question_id, user_id, reason, note)
VALUES ($1, $2, $3, $4)
ON CONFLICT (question_id, user_id) DO NOTHING
RETURNING id;

-- name: AptBumpReportCount :exec
-- Five distinct reports hide a question until someone reviews it.
UPDATE apt_questions
SET report_count = report_count + 1,
    status = CASE WHEN status = 'active' AND report_count + 1 >= 5 THEN 'hidden' ELSE status END
WHERE id = $1;

-- name: AptRecentAccuracy :one
-- Accuracy over the user's last 100 answers: the Aptitude score on the dashboard.
SELECT count(*)::int AS answered, (count(*) FILTER (WHERE is_correct))::int AS correct
FROM (SELECT a.is_correct FROM apt_practice_answers a
      JOIN apt_questions q ON q.id = a.question_id JOIN apt_topics t ON t.id = q.topic_id
      JOIN apt_subjects s ON s.id = t.subject_id
      WHERE a.user_id = $1 AND s.module = $2 ORDER BY a.created_at DESC LIMIT 100) x;

-- name: AptWeakTopics :many
SELECT t.slug, t.name, st.answered, st.correct
FROM apt_user_topic_stats st JOIN apt_topics t ON t.id = st.topic_id JOIN apt_subjects s ON s.id = t.subject_id
WHERE st.user_id = $1 AND s.module = $2 AND st.answered >= 5 AND st.correct * 100 < st.answered * 60
ORDER BY (st.correct::float / st.answered) ASC
LIMIT 3;

-- name: AptBumpDailyPractice :exec
INSERT INTO daily_activity (user_id, activity_date, mcqs_answered)
VALUES ($1, $2, 1)
ON CONFLICT (user_id, activity_date) DO UPDATE SET mcqs_answered = daily_activity.mcqs_answered + 1;

-- name: AptAccuracyAsOf :one
-- Accuracy over the user's last 100 answers given before a moment: one point on the readiness trend.
SELECT count(*)::int AS answered, (count(*) FILTER (WHERE is_correct))::int AS correct
FROM (SELECT a.is_correct FROM apt_practice_answers a
      JOIN apt_questions q ON q.id = a.question_id JOIN apt_topics t ON t.id = q.topic_id
      JOIN apt_subjects s ON s.id = t.subject_id
      WHERE a.user_id = $1 AND a.created_at < $2 AND s.module = $3 ORDER BY a.created_at DESC LIMIT 100) x;

-- name: AptAccuracyAsOfMany :many
-- The same accuracy as AptAccuracyAsOf, for several moments in one round trip. idx is the 1-based position in the list.
SELECT c.ord::int AS idx, x.answered, x.correct
FROM unnest($3::timestamptz[]) WITH ORDINALITY AS c(cutoff, ord)
CROSS JOIN LATERAL (
  SELECT count(*)::int AS answered, (count(*) FILTER (WHERE r.is_correct))::int AS correct
  FROM (SELECT a.is_correct FROM apt_practice_answers a
        JOIN apt_questions q ON q.id = a.question_id JOIN apt_topics t ON t.id = q.topic_id
        JOIN apt_subjects s ON s.id = t.subject_id
        WHERE a.user_id = $1 AND a.created_at < c.cutoff AND s.module = $2 ORDER BY a.created_at DESC LIMIT 100) r
) x
ORDER BY c.ord;
