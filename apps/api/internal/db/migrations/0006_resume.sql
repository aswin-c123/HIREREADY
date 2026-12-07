-- 0006: resume review module (additive only: new tables, nothing existing is altered).
--
-- The upload and its text are kept until the person deletes them. Deleting a resume deletes its checks with it.

CREATE TABLE resumes (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       text NOT NULL,
    file       bytea,                          -- the upload as received; null when the text was pasted
    mime       text NOT NULL DEFAULT '',
    body       text NOT NULL,                  -- the text read from the file
    doc        jsonb NOT NULL,                 -- the same text as sections, entries and lines
    lost       int  NOT NULL DEFAULT 0,        -- words the reader could not place; the page warns when not zero
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX resumes_user_idx ON resumes (user_id, created_at DESC);

-- One resume against one job. The row is also the writer's queue: while status is 'writing', the parts listed in
-- pending still need their suggestions.
CREATE TABLE resume_checks (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    resume_id      uuid NOT NULL REFERENCES resumes (id) ON DELETE CASCADE,
    role_title     text NOT NULL,
    jd_text        text NOT NULL,
    keywords       jsonb NOT NULL,
    report         jsonb NOT NULL,             -- score and advice for the resume as uploaded
    suggestions    jsonb NOT NULL DEFAULT '[]',
    pending        jsonb NOT NULL DEFAULT '[]',
    failed         jsonb NOT NULL DEFAULT '[]',
    units          int   NOT NULL DEFAULT 0,
    status         text  NOT NULL DEFAULT 'writing' CHECK (status IN ('writing', 'done', 'offline')),
    choices        jsonb NOT NULL DEFAULT '{}', -- what the person ticked, typed and edited
    score_original int   NOT NULL,
    score_now      int   NOT NULL,
    attempts       int   NOT NULL DEFAULT 0,
    run_after      timestamptz NOT NULL DEFAULT now(),
    locked_at      timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX resume_checks_user_idx ON resume_checks (user_id, created_at DESC);
CREATE INDEX resume_checks_resume_idx ON resume_checks (resume_id);
CREATE INDEX resume_checks_work_idx ON resume_checks (run_after) WHERE status = 'writing';
