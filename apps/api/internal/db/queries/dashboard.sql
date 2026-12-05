-- name: DsaTotals :one
SELECT (SELECT count(*) FROM problems)::int AS total,
       (SELECT count(*) FROM user_problem_progress up WHERE up.user_id = $1 AND up.status = 'solved')::int AS solved;

-- name: SolvedDates :many
SELECT solved_at FROM user_problem_progress
WHERE user_id = $1 AND status = 'solved' AND solved_at IS NOT NULL
ORDER BY solved_at;

-- name: ActivitySince :many
SELECT activity_date, problems_solved, submissions, mcqs_answered, exams_taken, matches_played, interviews_completed
FROM daily_activity
WHERE user_id = $1 AND activity_date >= $2
ORDER BY activity_date;

-- name: RecentSubmissions :many
SELECT s.id, s.status, s.passed, s.total, s.created_at, p.slug, p.title
FROM submissions s
JOIN problems p ON p.id = s.problem_id
WHERE s.user_id = $1 AND s.kind = 'submit'
ORDER BY s.created_at DESC
LIMIT $2;

-- name: ContinueProblems :many
SELECT p.slug, p.title, t.name AS topic_name, up.updated_at, (up.last_code <> '')::bool AS has_draft
FROM user_problem_progress up
JOIN problems p ON p.id = up.problem_id
JOIN dsa_topics t ON t.id = p.dsa_topic_id
WHERE up.user_id = $1 AND up.status = 'attempted'
ORDER BY up.updated_at DESC
LIMIT 3;

-- name: TopicSubmitStats :many
SELECT t.slug, t.name,
       count(s.id)::int AS submissions,
       (count(s.id) FILTER (WHERE s.status = 'accepted'))::int AS accepted,
       count(DISTINCT s.problem_id)::int AS problems_tried
FROM submissions s
JOIN problems p ON p.id = s.problem_id
JOIN dsa_topics t ON t.id = p.dsa_topic_id
WHERE s.user_id = $1 AND s.kind = 'submit'
GROUP BY t.slug, t.name;
