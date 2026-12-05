-- 0001: identity, activity and the DSA module.

CREATE TABLE users (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email            text NOT NULL,
    name             text NOT NULL DEFAULT '',
    avatar_url       text NOT NULL DEFAULT '',
    password_hash    text,
    auth_provider    text NOT NULL DEFAULT 'credentials' CHECK (auth_provider IN ('credentials', 'google')),
    timezone         text NOT NULL DEFAULT 'UTC',
    elo_rating       int  NOT NULL DEFAULT 1200,
    arena_wins       int  NOT NULL DEFAULT 0,
    arena_losses     int  NOT NULL DEFAULT 0,
    arena_draws      int  NOT NULL DEFAULT 0,
    current_streak   int  NOT NULL DEFAULT 0,
    longest_streak   int  NOT NULL DEFAULT 0,
    last_active_date date,
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_key ON users (lower(email));

CREATE TABLE daily_activity (
    user_id              uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    activity_date        date NOT NULL,
    problems_solved      int  NOT NULL DEFAULT 0,
    submissions          int  NOT NULL DEFAULT 0,
    mcqs_answered        int  NOT NULL DEFAULT 0,
    exams_taken          int  NOT NULL DEFAULT 0,
    matches_played       int  NOT NULL DEFAULT 0,
    interviews_completed int  NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, activity_date)
);

CREATE TABLE dsa_topics (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug        text NOT NULL UNIQUE,
    name        text NOT NULL,
    order_index int  NOT NULL DEFAULT 0,
    pos_x       int  NOT NULL DEFAULT 0,
    pos_y       int  NOT NULL DEFAULT 0
);

CREATE TABLE dsa_topic_edges (
    from_topic_id uuid NOT NULL REFERENCES dsa_topics (id) ON DELETE CASCADE,
    to_topic_id   uuid NOT NULL REFERENCES dsa_topics (id) ON DELETE CASCADE,
    PRIMARY KEY (from_topic_id, to_topic_id)
);

CREATE TABLE problems (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug               text NOT NULL UNIQUE,
    title              text NOT NULL,
    dsa_topic_id       uuid NOT NULL REFERENCES dsa_topics (id),
    difficulty         text NOT NULL CHECK (difficulty IN ('easy', 'medium', 'hard')),
    order_index        int  NOT NULL DEFAULT 0,
    description_md     text NOT NULL,
    constraints_md     text NOT NULL DEFAULT '',
    hints              text[] NOT NULL DEFAULT '{}',
    tags               text[] NOT NULL DEFAULT '{}',
    function_spec      jsonb NOT NULL,
    comparator         text NOT NULL DEFAULT 'exact' CHECK (comparator IN ('exact', 'unordered', 'unordered_deep', 'float')),
    starter_code       jsonb NOT NULL,
    reference_solution text NOT NULL,
    time_limit_ms      int  NOT NULL DEFAULT 1000,
    is_arena_eligible  boolean NOT NULL DEFAULT false,
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX problems_topic_idx ON problems (dsa_topic_id, order_index);

CREATE TABLE test_cases (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    problem_id  uuid NOT NULL REFERENCES problems (id) ON DELETE CASCADE,
    input       jsonb NOT NULL,
    expected    jsonb NOT NULL,
    is_hidden   boolean NOT NULL,
    is_stress   boolean NOT NULL DEFAULT false,
    group_name  text NOT NULL DEFAULT 'basic',
    explanation text NOT NULL DEFAULT '',
    order_index int  NOT NULL
);
CREATE INDEX test_cases_problem_idx ON test_cases (problem_id, order_index);

CREATE TABLE submissions (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    problem_id uuid NOT NULL REFERENCES problems (id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('run', 'submit', 'arena')),
    match_id   uuid,
    language   text NOT NULL DEFAULT 'python',
    code       text NOT NULL,
    status     text NOT NULL,
    passed     int  NOT NULL DEFAULT 0,
    total      int  NOT NULL DEFAULT 0,
    runtime_ms int  NOT NULL DEFAULT 0,
    results    jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX submissions_user_problem_idx ON submissions (user_id, problem_id, created_at DESC);
CREATE INDEX submissions_user_recent_idx ON submissions (user_id, created_at DESC);

CREATE TABLE user_problem_progress (
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    problem_id     uuid NOT NULL REFERENCES problems (id) ON DELETE CASCADE,
    status         text NOT NULL DEFAULT 'attempted' CHECK (status IN ('attempted', 'solved')),
    hints_revealed int  NOT NULL DEFAULT 0,
    last_code      text NOT NULL DEFAULT '',
    updated_at     timestamptz NOT NULL DEFAULT now(),
    solved_at      timestamptz,
    PRIMARY KEY (user_id, problem_id)
);
CREATE INDEX progress_user_recent_idx ON user_problem_progress (user_id, updated_at DESC);
