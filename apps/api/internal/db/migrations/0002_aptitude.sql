-- 0002: aptitude module (additive only: new tables, nothing existing is altered).

CREATE TABLE apt_subjects (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug        text NOT NULL UNIQUE,
    name        text NOT NULL,
    order_index int  NOT NULL DEFAULT 0,
    is_live     boolean NOT NULL DEFAULT false   -- false => shown as "coming soon"
);

CREATE TABLE apt_topics (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    subject_id  uuid NOT NULL REFERENCES apt_subjects (id),
    slug        text NOT NULL UNIQUE,
    name        text NOT NULL,
    order_index int  NOT NULL DEFAULT 0
);

CREATE TABLE apt_questions (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    key           text NOT NULL UNIQUE,          -- stable id from the content files, so re-seeding updates in place
    topic_id      uuid NOT NULL REFERENCES apt_topics (id),
    difficulty    text NOT NULL DEFAULT 'medium' CHECK (difficulty IN ('easy', 'medium', 'hard')),
    stem          text NOT NULL,
    options       jsonb NOT NULL,                -- ["400", "300", ...] in canonical order
    correct_index int  NOT NULL,
    explanation   text NOT NULL DEFAULT '',
    status        text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'hidden', 'retired')),
    report_count  int  NOT NULL DEFAULT 0,
    attempts      int  NOT NULL DEFAULT 0,
    correct_count int  NOT NULL DEFAULT 0,
    source        text NOT NULL DEFAULT '',
    source_id     text NOT NULL DEFAULT '',
    license       text NOT NULL DEFAULT '',
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CHECK (correct_index >= 0 AND correct_index < jsonb_array_length(options))
);
CREATE INDEX apt_questions_topic_idx ON apt_questions (topic_id, status);

CREATE TABLE apt_question_reports (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    question_id uuid NOT NULL REFERENCES apt_questions (id) ON DELETE CASCADE,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    reason      text NOT NULL CHECK (reason IN ('wrong_answer', 'unclear', 'typo', 'other')),
    note        text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (question_id, user_id)
);

-- One row per practice answer. option_order records the shuffle the user saw.
CREATE TABLE apt_practice_answers (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    question_id  uuid NOT NULL REFERENCES apt_questions (id) ON DELETE CASCADE,
    chosen_index int  NOT NULL,                  -- index in the canonical options
    is_correct   boolean NOT NULL,
    time_ms      int  NOT NULL DEFAULT 0,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX apt_practice_user_recent_idx ON apt_practice_answers (user_id, created_at DESC);
CREATE INDEX apt_practice_user_question_idx ON apt_practice_answers (user_id, question_id);

CREATE TABLE apt_user_topic_stats (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    topic_id   uuid NOT NULL REFERENCES apt_topics (id) ON DELETE CASCADE,
    answered   int NOT NULL DEFAULT 0,
    correct    int NOT NULL DEFAULT 0,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, topic_id)
);

CREATE TABLE apt_exam_templates (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug             text NOT NULL UNIQUE,
    name             text NOT NULL,
    description      text NOT NULL DEFAULT '',
    topic_slugs      text[] NOT NULL DEFAULT '{}',   -- empty = every live topic
    question_count   int  NOT NULL,
    duration_seconds int  NOT NULL,
    marks_correct    double precision NOT NULL DEFAULT 1,
    marks_wrong      double precision NOT NULL DEFAULT 0, -- stored positive; subtracted
    order_index      int  NOT NULL DEFAULT 0,
    is_active        boolean NOT NULL DEFAULT true
);

-- Question ids and marking rules are frozen at start so later edits never change a running or finished exam.
CREATE TABLE apt_exam_attempts (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    template_id      uuid REFERENCES apt_exam_templates (id),   -- null = custom exam
    title            text NOT NULL,
    status           text NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress', 'submitted', 'expired')),
    question_ids     uuid[] NOT NULL,
    option_orders    jsonb NOT NULL,                -- per question: the shuffled permutation of option indexes
    duration_seconds int  NOT NULL,
    marks_correct    double precision NOT NULL,
    marks_wrong      double precision NOT NULL,
    started_at       timestamptz NOT NULL DEFAULT now(),
    deadline_at      timestamptz NOT NULL,
    finished_at      timestamptz,
    score            double precision NOT NULL DEFAULT 0,
    correct_count    int NOT NULL DEFAULT 0,
    wrong_count      int NOT NULL DEFAULT 0,
    skipped_count    int NOT NULL DEFAULT 0
);
-- A user can have only one exam running at a time.
CREATE UNIQUE INDEX apt_exam_one_active_idx ON apt_exam_attempts (user_id) WHERE status = 'in_progress';
CREATE INDEX apt_exam_user_idx ON apt_exam_attempts (user_id, started_at DESC);
CREATE INDEX apt_exam_deadline_idx ON apt_exam_attempts (deadline_at) WHERE status = 'in_progress';
CREATE INDEX apt_exam_template_score_idx ON apt_exam_attempts (template_id, score) WHERE status <> 'in_progress';

CREATE TABLE apt_exam_answers (
    attempt_id   uuid NOT NULL REFERENCES apt_exam_attempts (id) ON DELETE CASCADE,
    question_id  uuid NOT NULL REFERENCES apt_questions (id) ON DELETE CASCADE,
    chosen_index int,                                 -- canonical index; null = cleared / skipped
    flagged      boolean NOT NULL DEFAULT false,
    time_ms      int NOT NULL DEFAULT 0,
    is_correct   boolean,                             -- filled at scoring
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (attempt_id, question_id)
);

INSERT INTO apt_subjects (slug, name, order_index, is_live) VALUES
    ('quantitative', 'Quantitative', 1, true),
    ('verbal', 'Verbal ability', 2, false),
    ('logical', 'Logical reasoning', 3, false);
