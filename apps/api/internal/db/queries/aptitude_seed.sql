-- name: AptUpsertSubject :one
INSERT INTO apt_subjects (slug, name, order_index, is_live, module) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name, order_index = EXCLUDED.order_index, is_live = EXCLUDED.is_live, module = EXCLUDED.module
RETURNING id;

-- name: AptUpsertTopic :one
INSERT INTO apt_topics (subject_id, slug, name, order_index, note, note_source, note_url, note_license) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (slug) DO UPDATE SET subject_id = EXCLUDED.subject_id, name = EXCLUDED.name, order_index = EXCLUDED.order_index,
    note = EXCLUDED.note, note_source = EXCLUDED.note_source, note_url = EXCLUDED.note_url, note_license = EXCLUDED.note_license
RETURNING id;

-- name: AptUpsertQuestion :exec
-- Content fields are refreshed; status is kept (a question hidden by reports stays hidden), except retired -> active.
INSERT INTO apt_questions (key, topic_id, difficulty, stem, options, correct_index, explanation, source, source_id, license)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (key) DO UPDATE SET
    topic_id = EXCLUDED.topic_id, difficulty = EXCLUDED.difficulty, stem = EXCLUDED.stem, options = EXCLUDED.options,
    correct_index = EXCLUDED.correct_index, explanation = EXCLUDED.explanation, source = EXCLUDED.source,
    source_id = EXCLUDED.source_id, license = EXCLUDED.license, updated_at = now(),
    status = CASE WHEN apt_questions.status = 'retired' THEN 'active' ELSE apt_questions.status END;

-- name: AptRetireMissingQuestions :execrows
-- Only touches the module being seeded, so seeding one module never retires another's questions.
UPDATE apt_questions q SET status = 'retired', updated_at = now()
FROM apt_topics t JOIN apt_subjects s ON s.id = t.subject_id
WHERE t.id = q.topic_id AND s.module = $2
  AND q.source <> '' AND q.status <> 'retired' AND q.key <> ALL($1::text[]);

-- name: AptUpsertExamTemplate :exec
INSERT INTO apt_exam_templates (slug, name, description, topic_slugs, question_count, duration_seconds, marks_correct, marks_wrong, order_index, is_active, module)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, true, $10)
ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name, description = EXCLUDED.description, topic_slugs = EXCLUDED.topic_slugs,
    question_count = EXCLUDED.question_count, duration_seconds = EXCLUDED.duration_seconds, marks_correct = EXCLUDED.marks_correct,
    marks_wrong = EXCLUDED.marks_wrong, order_index = EXCLUDED.order_index, is_active = true, module = EXCLUDED.module;

-- name: AptDeactivateOtherTemplates :exec
UPDATE apt_exam_templates SET is_active = false WHERE module = $2 AND slug <> ALL($1::text[]);
