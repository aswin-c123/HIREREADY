-- Synthetic history for the scratch database hireready_perf ONLY. Run once, after the content is seeded and
-- after one probe user (probe@perf.test) has been registered through the API.
-- Every synthetic user gets the probe's password hash, so all of them can sign in with the probe's password.
-- Sizes: 1,000 users, 200,000 practice answers, 30,000 submissions, 3,000 exam attempts, 60,000 activity days.

INSERT INTO users (email, name, password_hash, timezone)
SELECT 'perfuser' || lpad(g::text, 4, '0') || '@perf.test', 'Perf User ' || g,
       (SELECT password_hash FROM users WHERE email = 'probe@perf.test'), 'UTC'
FROM generate_series(1, 1000) g;

CREATE TEMP TABLE qn AS SELECT id, topic_id, row_number() OVER () AS n FROM apt_questions;
CREATE INDEX ON qn (n);
CREATE TEMP TABLE pn AS SELECT id, row_number() OVER () AS n FROM problems;
CREATE INDEX ON pn (n);

CREATE TEMP TABLE pa AS
SELECT u.id AS uid, 1 + floor(random() * (SELECT count(*) FROM qn))::int AS n, (random() < 0.55) AS ok,
       now() - (random() * 90 || ' days')::interval AS ts
FROM users u, generate_series(1, 200) WHERE u.email LIKE 'perfuser%';

INSERT INTO apt_practice_answers (user_id, question_id, chosen_index, is_correct, time_ms, created_at)
SELECT pa.uid, qn.id, 0, pa.ok, 20000, pa.ts FROM pa JOIN qn ON qn.n = pa.n;

INSERT INTO apt_user_topic_stats (user_id, topic_id, answered, correct)
SELECT pa.uid, qn.topic_id, count(*), count(*) FILTER (WHERE pa.ok)
FROM pa JOIN qn ON qn.n = pa.n GROUP BY 1, 2;

CREATE TEMP TABLE ps AS
SELECT u.id AS uid, 1 + floor(random() * (SELECT count(*) FROM pn))::int AS n, (random() < 0.4) AS ok,
       now() - (random() * 90 || ' days')::interval AS ts
FROM users u, generate_series(1, 30) WHERE u.email LIKE 'perfuser%';

INSERT INTO submissions (user_id, problem_id, kind, code, status, passed, total, runtime_ms, results, created_at)
SELECT ps.uid, pn.id, 'submit', 'def solve(*a):' || chr(10) || '    return None', CASE WHEN ps.ok THEN 'accepted' ELSE 'wrong_answer' END,
       CASE WHEN ps.ok THEN 20 ELSE 11 END, 20, 35, '{}', ps.ts
FROM ps JOIN pn ON pn.n = ps.n;

INSERT INTO user_problem_progress (user_id, problem_id, status, solved_at)
SELECT user_id, problem_id, CASE WHEN bool_or(status = 'accepted') THEN 'solved' ELSE 'attempted' END,
       CASE WHEN bool_or(status = 'accepted') THEN now() END
FROM submissions WHERE user_id IN (SELECT id FROM users WHERE email LIKE 'perfuser%') GROUP BY 1, 2;

INSERT INTO apt_exam_attempts (user_id, template_id, title, status, question_ids, option_orders, duration_seconds, marks_correct, marks_wrong,
                               started_at, deadline_at, finished_at, score, correct_count, wrong_count, skipped_count, module)
SELECT u.id, t.id, t.name, 'submitted', ARRAY(SELECT id FROM qn LIMIT 20), '{}', 1200, 1, 0.25,
       now() - (g || ' days')::interval, now() - (g || ' days')::interval + interval '20 minutes', now() - (g || ' days')::interval + interval '15 minutes',
       (random() * 20)::float, 10, 5, 5, 'aptitude'
FROM users u, generate_series(1, 3) g, (SELECT id, name FROM apt_exam_templates WHERE slug = 'quant-mini') t
WHERE u.email LIKE 'perfuser%';

INSERT INTO daily_activity (user_id, activity_date, problems_solved, submissions, mcqs_answered)
SELECT u.id, (current_date - g), (random() * 3)::int, (random() * 6)::int, (random() * 30)::int
FROM users u, generate_series(0, 59) g WHERE u.email LIKE 'perfuser%';

ANALYZE;
SELECT 'users' AS t, count(*) FROM users UNION ALL SELECT 'apt_practice_answers', count(*) FROM apt_practice_answers
UNION ALL SELECT 'submissions', count(*) FROM submissions UNION ALL SELECT 'user_problem_progress', count(*) FROM user_problem_progress
UNION ALL SELECT 'apt_exam_attempts', count(*) FROM apt_exam_attempts UNION ALL SELECT 'daily_activity', count(*) FROM daily_activity
UNION ALL SELECT 'apt_questions', count(*) FROM apt_questions UNION ALL SELECT 'problems', count(*) FROM problems;
