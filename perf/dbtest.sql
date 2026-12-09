\timing on
\echo '--- sizes'
select relname, n_live_tup from pg_stat_user_tables where relname in ('apt_questions','apt_practice_answers','submissions','daily_activity','users') order by 1;
select (select id from users where email like 'perfuser0042%' limit 1) as uid \gset
select id as tid from apt_topics where slug in (select slug from apt_topics order by id limit 1) \gset
\echo '--- 1 AptNextPracticeQuestion'
explain (analyze, buffers, costs off) SELECT q.id, q.stem, q.options, q.difficulty FROM apt_questions q WHERE q.topic_id = :tid AND q.status = 'active' ORDER BY (SELECT max(a.created_at) FROM apt_practice_answers a WHERE a.user_id = :'uid' AND a.question_id = q.id) NULLS FIRST, random() LIMIT 1;
\echo '--- 2 AptPickExamQuestions'
explain (analyze, buffers, costs off) SELECT q.id FROM apt_questions q JOIN apt_topics t ON t.id = q.topic_id JOIN apt_subjects s ON s.id = t.subject_id WHERE q.status = 'active' AND s.is_live AND s.module = 'aptitude' AND (cardinality('{}'::text[]) = 0 OR t.slug = ANY('{}'::text[])) ORDER BY random() LIMIT 25;
\echo '--- 3 AptRecentAccuracy'
explain (analyze, buffers, costs off) SELECT count(*)::int, (count(*) FILTER (WHERE is_correct))::int FROM (SELECT a.is_correct FROM apt_practice_answers a JOIN apt_questions q ON q.id = a.question_id JOIN apt_topics t ON t.id = q.topic_id JOIN apt_subjects s ON s.id = t.subject_id WHERE a.user_id = :'uid' AND s.module = 'aptitude' ORDER BY a.created_at DESC LIMIT 100) x;
\echo '--- 4 AptAccuracyAsOf'
explain (analyze, buffers, costs off) SELECT count(*)::int, (count(*) FILTER (WHERE is_correct))::int FROM (SELECT a.is_correct FROM apt_practice_answers a JOIN apt_questions q ON q.id = a.question_id JOIN apt_topics t ON t.id = q.topic_id JOIN apt_subjects s ON s.id = t.subject_id WHERE a.user_id = :'uid' AND a.created_at < now() - interval '3 days' AND s.module = 'aptitude' ORDER BY a.created_at DESC LIMIT 100) x;
\echo '--- indexes on apt_practice_answers / apt_questions'
select indexname, indexdef from pg_indexes where tablename in ('apt_practice_answers','apt_questions') order by 1;
