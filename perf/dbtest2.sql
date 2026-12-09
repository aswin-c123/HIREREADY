\timing on
select (select id from users where email like 'perfuser0042%' limit 1) as uid \gset
select topic_id as tid, count(*) from apt_questions where status='active' group by 1 order by 2 desc limit 1 \gset
\echo '--- 1 AptNextPracticeQuestion (largest topic)'
explain (analyze, buffers, costs off) SELECT q.id, q.stem, q.options, q.difficulty FROM apt_questions q WHERE q.topic_id = :'tid' AND q.status = 'active' ORDER BY (SELECT max(a.created_at) FROM apt_practice_answers a WHERE a.user_id = :'uid' AND a.question_id = q.id) NULLS FIRST, random() LIMIT 1;
