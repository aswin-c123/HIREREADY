#!/usr/bin/env bash
# Writes perf/results/world.json: the synthetic users, the problems with a correct solution, and the live topics.
cd "$(dirname "$0")/.."
docker exec deploy-postgres-1 psql -U hireready -d hireready_perf -tAq -c "select json_build_object(
 'users', (select json_agg(json_build_object('id', id, 'email', email) order by email) from users where email like 'perfuser%'),
 'problems', (select json_agg(json_build_object('slug', slug, 'name', coalesce(function_spec->>'name', ''), 'solution', reference_solution)) from problems where function_spec ? 'name' and function_spec ? 'params'),
 'apt_topics', (select json_agg(t.slug) from apt_topics t join apt_subjects s on s.id = t.subject_id where s.module = 'aptitude' and s.is_live),
 'cs_topics', (select json_agg(t.slug) from apt_topics t join apt_subjects s on s.id = t.subject_id where s.module = 'corecs' and s.is_live))" > perf/results/world.json
python -c "import json;w=json.load(open('perf/results/world.json'));print({k:len(v) for k,v in w.items()})"
