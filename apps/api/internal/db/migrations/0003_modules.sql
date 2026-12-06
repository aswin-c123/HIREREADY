-- 0003: one practice-and-exam engine, several modules (additive only: new columns with defaults).
-- Every existing row belongs to 'aptitude'. Core CS rows are written by its own seed.

ALTER TABLE apt_subjects       ADD COLUMN module text NOT NULL DEFAULT 'aptitude';
ALTER TABLE apt_exam_templates ADD COLUMN module text NOT NULL DEFAULT 'aptitude';
ALTER TABLE apt_exam_attempts  ADD COLUMN module text NOT NULL DEFAULT 'aptitude';

-- A short concept note per topic, with where it came from (shown next to the note).
ALTER TABLE apt_topics
    ADD COLUMN note         text NOT NULL DEFAULT '',
    ADD COLUMN note_source  text NOT NULL DEFAULT '',
    ADD COLUMN note_url     text NOT NULL DEFAULT '',
    ADD COLUMN note_license text NOT NULL DEFAULT '';

CREATE INDEX apt_subjects_module_idx ON apt_subjects (module);
