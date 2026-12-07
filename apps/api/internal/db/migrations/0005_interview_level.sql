-- The candidate can say how experienced the role is, and a technical interview can run to 20 questions.
ALTER TABLE interviews ADD COLUMN level text NOT NULL DEFAULT 'auto' CHECK (level IN ('auto', 'fresher', 'mid', 'senior'));
ALTER TABLE interviews DROP CONSTRAINT interviews_question_count_check;
ALTER TABLE interviews ADD CONSTRAINT interviews_question_count_check CHECK (question_count BETWEEN 5 AND 20);
