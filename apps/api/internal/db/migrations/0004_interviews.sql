-- 0004: mock interview module (additive only: new tables, nothing existing is altered).
--
-- Postgres is the single source of truth for an interview. The AI service keeps no state, so it can crash
-- and restart at any time; every call carries what it needs.

CREATE TABLE interviews (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind             text NOT NULL CHECK (kind IN ('technical', 'hr', 'mixed')),
    mode             text NOT NULL CHECK (mode IN ('voice', 'text')),
    status           text NOT NULL DEFAULT 'planning'
                     CHECK (status IN ('planning', 'ready', 'active', 'finishing', 'finished', 'failed', 'abandoned')),
    question_count   int  NOT NULL CHECK (question_count BETWEEN 5 AND 12),
    jd_text          text NOT NULL,
    resume_text      text NOT NULL,
    role_title       text NOT NULL DEFAULT '',
    analysis         jsonb NOT NULL DEFAULT '{}',      -- role, level, requirements and how the resume shows them, claims
    topics           jsonb NOT NULL DEFAULT '[]',      -- the plan: questions, key points, references, enabled flags
    warnings         jsonb NOT NULL DEFAULT '[]',
    error            text NOT NULL DEFAULT '',
    cur_idx          int  NOT NULL DEFAULT 0,          -- index into topics of the topic being asked
    planned_seconds  int  NOT NULL DEFAULT 0,
    started_at       timestamptz,
    ended_at         timestamptz,
    last_activity_at timestamptz NOT NULL DEFAULT now(),
    report           jsonb,
    created_at       timestamptz NOT NULL DEFAULT now()
);
-- one running interview per user
CREATE UNIQUE INDEX interviews_one_active_per_user ON interviews (user_id) WHERE status = 'active';
CREATE INDEX interviews_user_idx ON interviews (user_id, created_at DESC);
CREATE INDEX interviews_active_idx ON interviews (status, last_activity_at) WHERE status = 'active';

CREATE TABLE interview_turns (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    interview_id uuid NOT NULL REFERENCES interviews (id) ON DELETE CASCADE,
    seq         int  NOT NULL,
    topic_idx   int  NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('question', 'follow_up', 'clarify')),
    question    text NOT NULL,
    answer      text,
    answer_ms   int  NOT NULL DEFAULT 0,
    asked_at    timestamptz NOT NULL DEFAULT now(),
    answered_at timestamptz,
    flags       jsonb NOT NULL DEFAULT '[]',
    UNIQUE (interview_id, seq)
);

-- one grade per topic (the main question and its follow-ups are graded together)
CREATE TABLE interview_evals (
    interview_id uuid NOT NULL REFERENCES interviews (id) ON DELETE CASCADE,
    topic_idx    int  NOT NULL,
    status       text NOT NULL CHECK (status IN ('queued', 'graded', 'skipped', 'failed')),
    data         jsonb NOT NULL DEFAULT '{}',
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (interview_id, topic_idx)
);

-- background work: planning, grading, the report. Retried with a delay, safe to run twice.
CREATE TABLE interview_jobs (
    id           bigserial PRIMARY KEY,
    interview_id uuid NOT NULL REFERENCES interviews (id) ON DELETE CASCADE,
    kind         text NOT NULL CHECK (kind IN ('plan', 'evaluate', 'report')),
    topic_idx    int,
    status       text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'done', 'failed')),
    attempts     int  NOT NULL DEFAULT 0,
    run_after    timestamptz NOT NULL DEFAULT now(),
    locked_at    timestamptz,
    last_error   text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX interview_jobs_due_idx ON interview_jobs (run_after) WHERE status IN ('queued', 'running');

-- what happened, in order, with timings from the AI calls. For debugging and for tuning.
CREATE TABLE interview_events (
    id           bigserial PRIMARY KEY,
    interview_id uuid NOT NULL REFERENCES interviews (id) ON DELETE CASCADE,
    at           timestamptz NOT NULL DEFAULT now(),
    type         text NOT NULL,
    data         jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX interview_events_idx ON interview_events (interview_id, id);
