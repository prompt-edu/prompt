-- =============================================================================
-- PROMPT 2.0 -- thesis live-demo RESET : assessment service DB
-- =============================================================================
-- Gives Mark a completed assessment (grade suggestion + instructor comment) in
-- the Assessment phase of his two past courses, so the assessment StudentDetail
-- component renders in his student-history view:
--   Privacy Seminar -> FAIL (grade 5.0), privacy-themed comment
--   Scaling Startups        -> PASS (grade 1.7), praise
--
-- Runs against the ASSESSMENT database (container prompt-db-assessment).
-- Idempotent: ON CONFLICT (course_participation_id, course_phase_id) DO UPDATE.
--
-- Run: docker exec -i prompt-db-assessment psql -U prompt-postgres -d prompt < demo/reset_assessments.sql
-- =============================================================================

BEGIN;

INSERT INTO assessment_completion
  (course_participation_id, course_phase_id, completed_at, author, comment, grade_suggestion, completed)
VALUES
  (md5('demo-ip-cp-mark')::uuid, md5('demo-ip-phase-assess')::uuid,
   TIMESTAMPTZ '2025-07-25 16:00+02', 'Prof. Ben Klein',
   'Solid technically, but ignored basic data-minimization. Cannot pass.',
   5.0, true),
  (md5('demo-ss-cp-mark')::uuid, md5('demo-ss-phase-assess')::uuid,
   TIMESTAMPTZ '2025-02-20 11:00+01', 'Prof. Anna Weber',
   'Outstanding work scaling the project to thousands of users. Excellent execution.',
   1.7, true)
ON CONFLICT (course_participation_id, course_phase_id) DO UPDATE SET
  completed_at     = EXCLUDED.completed_at,
  author           = EXCLUDED.author,
  comment          = EXCLUDED.comment,
  grade_suggestion = EXCLUDED.grade_suggestion,
  completed        = EXCLUDED.completed;

COMMIT;

SELECT course_phase_id, author, grade_suggestion, completed FROM assessment_completion
WHERE course_participation_id IN (md5('demo-ip-cp-mark')::uuid, md5('demo-ss-cp-mark')::uuid);
