-- name: ListTopicsWithProgress :many
SELECT t.id, t.slug, t.name, t.order_index, t.pos_x, t.pos_y,
       count(p.id)::int AS total,
       (count(up.problem_id) FILTER (WHERE up.status = 'solved'))::int AS solved
FROM dsa_topics t
LEFT JOIN problems p ON p.dsa_topic_id = t.id
LEFT JOIN user_problem_progress up ON up.problem_id = p.id AND up.user_id = $1
GROUP BY t.id
ORDER BY t.order_index;

-- name: ListTopicEdges :many
SELECT f.slug AS from_slug, t.slug AS to_slug
FROM dsa_topic_edges e
JOIN dsa_topics f ON f.id = e.from_topic_id
JOIN dsa_topics t ON t.id = e.to_topic_id;

-- name: ListProblemsByTopic :many
SELECT p.slug, p.title, p.difficulty, p.order_index,
       coalesce(up.status, '')::text AS status
FROM problems p
JOIN dsa_topics t ON t.id = p.dsa_topic_id
LEFT JOIN user_problem_progress up ON up.problem_id = p.id AND up.user_id = $1
WHERE t.slug = $2
ORDER BY p.order_index;

-- name: GetProblemBySlug :one
SELECT p.*, t.slug AS topic_slug, t.name AS topic_name
FROM problems p
JOIN dsa_topics t ON t.id = p.dsa_topic_id
WHERE p.slug = $1;

-- name: ProblemPosition :one
SELECT (SELECT count(*) FROM problems q WHERE q.dsa_topic_id = p.dsa_topic_id AND q.order_index <= p.order_index)::int AS position,
       (SELECT count(*) FROM problems q WHERE q.dsa_topic_id = p.dsa_topic_id)::int AS in_topic
FROM problems p WHERE p.id = $1;

-- name: ListTestCases :many
SELECT * FROM test_cases WHERE problem_id = $1 ORDER BY order_index;

-- name: ListVisibleTestCases :many
SELECT * FROM test_cases WHERE problem_id = $1 AND NOT is_hidden ORDER BY order_index;

-- name: GetProgress :one
SELECT * FROM user_problem_progress WHERE user_id = $1 AND problem_id = $2;

-- name: SaveDraft :exec
INSERT INTO user_problem_progress (user_id, problem_id, last_code)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, problem_id) DO UPDATE
SET last_code = EXCLUDED.last_code, updated_at = now();

-- name: RevealHint :one
INSERT INTO user_problem_progress (user_id, problem_id, hints_revealed)
VALUES ($1, $2, LEAST(1, sqlc.arg(max_hints)::int))
ON CONFLICT (user_id, problem_id) DO UPDATE
SET hints_revealed = LEAST(user_problem_progress.hints_revealed + 1, sqlc.arg(max_hints)::int),
    updated_at = now()
RETURNING hints_revealed;

-- name: MarkSolved :exec
INSERT INTO user_problem_progress (user_id, problem_id, status, last_code, solved_at)
VALUES ($1, $2, 'solved', $3, now())
ON CONFLICT (user_id, problem_id) DO UPDATE
SET status = 'solved', last_code = EXCLUDED.last_code, updated_at = now(),
    solved_at = coalesce(user_problem_progress.solved_at, now());

-- name: MarkAttempted :exec
INSERT INTO user_problem_progress (user_id, problem_id, last_code)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, problem_id) DO UPDATE
SET last_code = EXCLUDED.last_code, updated_at = now();

-- name: CreateSubmission :one
INSERT INTO submissions (user_id, problem_id, kind, code, status, passed, total, runtime_ms, results)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, created_at;

-- name: ListSubmissions :many
SELECT id, status, passed, total, runtime_ms, created_at
FROM submissions
WHERE user_id = $1 AND problem_id = $2 AND kind = 'submit'
ORDER BY created_at DESC
LIMIT 20;

-- name: GetSubmission :one
SELECT * FROM submissions WHERE id = $1 AND user_id = $2;

-- Content import (cmd/seed)

-- name: UpsertTopic :one
INSERT INTO dsa_topics (slug, name, order_index, pos_x, pos_y)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (slug) DO UPDATE
SET name = EXCLUDED.name, order_index = EXCLUDED.order_index, pos_x = EXCLUDED.pos_x, pos_y = EXCLUDED.pos_y
RETURNING id;

-- name: DeleteTopicEdges :exec
DELETE FROM dsa_topic_edges;

-- name: InsertTopicEdge :exec
INSERT INTO dsa_topic_edges (from_topic_id, to_topic_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: UpsertProblem :one
INSERT INTO problems (slug, title, dsa_topic_id, difficulty, order_index, description_md, constraints_md,
                      hints, tags, function_spec, comparator, starter_code, reference_solution, time_limit_ms, is_arena_eligible)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
ON CONFLICT (slug) DO UPDATE
SET title = EXCLUDED.title, dsa_topic_id = EXCLUDED.dsa_topic_id, difficulty = EXCLUDED.difficulty,
    order_index = EXCLUDED.order_index, description_md = EXCLUDED.description_md,
    constraints_md = EXCLUDED.constraints_md, hints = EXCLUDED.hints, tags = EXCLUDED.tags,
    function_spec = EXCLUDED.function_spec, comparator = EXCLUDED.comparator,
    starter_code = EXCLUDED.starter_code, reference_solution = EXCLUDED.reference_solution,
    time_limit_ms = EXCLUDED.time_limit_ms, is_arena_eligible = EXCLUDED.is_arena_eligible, updated_at = now()
RETURNING id;

-- name: DeleteTestCases :exec
DELETE FROM test_cases WHERE problem_id = $1;

-- name: InsertTestCase :exec
INSERT INTO test_cases (problem_id, input, expected, is_hidden, is_stress, group_name, explanation, order_index)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);
