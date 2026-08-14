-- =============================================================================
-- PROMPT 2.0 -- thesis live-demo RESET  (features 1 & 2: student history + notes)
-- =============================================================================
-- Restores the demo to its pre-run state. Safe to run before every rehearsal.
-- Covers:
--   * Mark Zuckerberg's application to "How to Be a CEO": answers filled,
--     decision reset to `not_assessed` (undoes a live reject).
--   * Mark's student history: enrolled in two past courses --
--       - "Privacy Seminar"          -> Assessment FAILED (the joke)
--       - "Scaling Startups"          -> all phases PASSED
--   * Instructor notes on Mark: 3 pre-seeded notes by 2 fictional co-lecturers
--     (Prof. Drucker, Prof. Christensen), one with an edit history (2 versions).
--   * Jeff Bezos' application: answers filled, decision reset (2nd note-demo student).
--   * Wipes any notes YOU create live on Mark or Jeff, then restores the seed set.
--
-- Prerequisites (run once):
--   demo/seed_demo_cohort.sql        (the 20-CEO cohort -- Mark=n6, Jeff=n7)
--   demo/setup_application_form.sql  (the CEO application questions)
--
-- Idempotent. Run:
--   docker exec -i prompt-db psql -U prompt-postgres -d prompt < demo/reset_demo.sql
-- =============================================================================

\set ceo_course        '6349ea84-3708-4a62-8e7e-47c7ef69f1bc'
\set ceo_app_phase     '3ae5c884-3c4d-4630-bbce-c3cc524df8fb'
-- phase types
\set type_application  '96c7af5d-b45e-4227-9cd3-3bbfdadb6e23'
\set type_team         '7337ddb6-9e1b-4f0c-b092-eeceaeb77bb4'
\set type_assessment   'af769439-4da3-40fc-93ca-9da15ec8a072'
-- Mark's Keycloak subject id (the "Mark Zuckerberg" Keycloak user). Update this
-- if you ever recreate that user. Used to purge his export/deletion records --
-- the retained deletion request has its student_id nulled, so the sub is the
-- only stable link back to him.
\set mark_user_id      '618caff1-59f5-48b6-a05b-357a94b34233'

BEGIN;

-- ---------------------------------------------------------------------------
-- 0) Clear Mark's prior privacy export + deletion records, so every run starts
--    fresh: no 30-day export rate-limit, no stale "already requested" state.
-- ---------------------------------------------------------------------------
DELETE FROM privacy_export_document WHERE export_id IN (
  SELECT id FROM privacy_export
  WHERE user_id = :'mark_user_id'::uuid OR student_id = md5('demo-cohort-student-6')::uuid);
DELETE FROM privacy_export
  WHERE user_id = :'mark_user_id'::uuid OR student_id = md5('demo-cohort-student-6')::uuid;
DELETE FROM privacy_deletion_request  -- cascades privacy_deletion_subrequest
  WHERE user_id = :'mark_user_id'::uuid OR student_id = md5('demo-cohort-student-6')::uuid;

-- ---------------------------------------------------------------------------
-- 1) Past courses for Mark's student history (idempotent structure)
-- ---------------------------------------------------------------------------
INSERT INTO course
  (id, name, start_date, end_date, semester_tag, course_type, ects,
   restricted_data, student_readable_data, template, archived, short_description, long_description)
VALUES
  (md5('demo-course-intro-privacy')::uuid, 'Privacy Seminar',
   DATE '2025-04-01', DATE '2025-07-31', 'ss25', 'seminar', 5,
   '{}'::jsonb, '{"icon":"shield","bg-color":"bg-red-100"}'::jsonb, false, false,
   'Data protection, consent, and the GDPR.',
   'A project-based seminar on privacy engineering, data minimization and the GDPR. The one seminar every future CEO should not fail.'),
  (md5('demo-course-scaling')::uuid, 'Scaling Startups',
   DATE '2024-10-01', DATE '2025-02-28', 'ws2425', 'practical course', 10,
   '{}'::jsonb, '{"icon":"trending-up","bg-color":"bg-green-100"}'::jsonb, false, false,
   'From product-market fit to hypergrowth.',
   'A hands-on course on growing a company from its first users to global scale: hiring, operations, and fundraising.')
ON CONFLICT (id) DO UPDATE SET
  name = EXCLUDED.name, course_type = EXCLUDED.course_type,
  short_description = EXCLUDED.short_description, long_description = EXCLUDED.long_description,
  student_readable_data = EXCLUDED.student_readable_data;

-- phases (Application -> Team Allocation -> Assessment) for each course
INSERT INTO course_phase (id, course_id, name, restricted_data, is_initial_phase, course_phase_type_id, student_readable_data)
VALUES
  -- Privacy Seminar
  (md5('demo-ip-phase-app')::uuid,    md5('demo-course-intro-privacy')::uuid, 'Application',     '{}'::jsonb, true,  :'type_application', '{}'::jsonb),
  (md5('demo-ip-phase-team')::uuid,   md5('demo-course-intro-privacy')::uuid, 'Team Allocation', '{}'::jsonb, false, :'type_team',        '{}'::jsonb),
  (md5('demo-ip-phase-assess')::uuid, md5('demo-course-intro-privacy')::uuid, 'Assessment',      '{}'::jsonb, false, :'type_assessment',  '{}'::jsonb),
  -- Scaling Startups
  (md5('demo-ss-phase-app')::uuid,    md5('demo-course-scaling')::uuid,       'Application',     '{}'::jsonb, true,  :'type_application', '{}'::jsonb),
  (md5('demo-ss-phase-team')::uuid,   md5('demo-course-scaling')::uuid,       'Team Allocation', '{}'::jsonb, false, :'type_team',        '{}'::jsonb),
  (md5('demo-ss-phase-assess')::uuid, md5('demo-course-scaling')::uuid,       'Assessment',      '{}'::jsonb, false, :'type_assessment',  '{}'::jsonb)
ON CONFLICT (id) DO NOTHING;

-- phase ordering graph (App -> Team -> Assessment)
INSERT INTO course_phase_graph (from_course_phase_id, to_course_phase_id)
VALUES
  (md5('demo-ip-phase-app')::uuid,  md5('demo-ip-phase-team')::uuid),
  (md5('demo-ip-phase-team')::uuid, md5('demo-ip-phase-assess')::uuid),
  (md5('demo-ss-phase-app')::uuid,  md5('demo-ss-phase-team')::uuid),
  (md5('demo-ss-phase-team')::uuid, md5('demo-ss-phase-assess')::uuid)
ON CONFLICT DO NOTHING;

-- ---------------------------------------------------------------------------
-- 2) Mark's participations + pass status in the past courses
--    (DO UPDATE so the pass status is restored even if it was changed)
-- ---------------------------------------------------------------------------
INSERT INTO course_participation (id, course_id, student_id) VALUES
  (md5('demo-ip-cp-mark')::uuid, md5('demo-course-intro-privacy')::uuid, md5('demo-cohort-student-6')::uuid),
  (md5('demo-ss-cp-mark')::uuid, md5('demo-course-scaling')::uuid,       md5('demo-cohort-student-6')::uuid)
ON CONFLICT DO NOTHING;

INSERT INTO course_phase_participation (course_participation_id, course_phase_id, pass_status, restricted_data, student_readable_data)
VALUES
  -- Privacy Seminar: got in, took part, FAILED the assessment
  (md5('demo-ip-cp-mark')::uuid, md5('demo-ip-phase-app')::uuid,    'passed',       '{}'::jsonb, '{}'::jsonb),
  (md5('demo-ip-cp-mark')::uuid, md5('demo-ip-phase-team')::uuid,   'passed',       '{}'::jsonb, '{}'::jsonb),
  (md5('demo-ip-cp-mark')::uuid, md5('demo-ip-phase-assess')::uuid, 'failed',       '{}'::jsonb, '{}'::jsonb),
  -- Scaling Startups: passed everything
  (md5('demo-ss-cp-mark')::uuid, md5('demo-ss-phase-app')::uuid,    'passed',       '{}'::jsonb, '{}'::jsonb),
  (md5('demo-ss-cp-mark')::uuid, md5('demo-ss-phase-team')::uuid,   'passed',       '{}'::jsonb, '{}'::jsonb),
  (md5('demo-ss-cp-mark')::uuid, md5('demo-ss-phase-assess')::uuid, 'passed',       '{}'::jsonb, '{}'::jsonb)
ON CONFLICT (course_participation_id, course_phase_id) DO UPDATE SET pass_status = EXCLUDED.pass_status;

-- Teammates for Mark's history teams (cohort CEOs) -- enrolled in the TEAM phase
-- so the team-allocation detail can resolve real member names. See reset_teams.sql.
--   Intro to Privacy team: Jensen(2), Elon(5), Sam(10)   Scaling team: Jeff(7), Larry(11), Sergey(12)
INSERT INTO course_participation (id, course_id, student_id) VALUES
  (md5('demo-ip-cp-2')::uuid,  md5('demo-course-intro-privacy')::uuid, md5('demo-cohort-student-2')::uuid),
  (md5('demo-ip-cp-5')::uuid,  md5('demo-course-intro-privacy')::uuid, md5('demo-cohort-student-5')::uuid),
  (md5('demo-ip-cp-10')::uuid, md5('demo-course-intro-privacy')::uuid, md5('demo-cohort-student-10')::uuid),
  (md5('demo-ss-cp-7')::uuid,  md5('demo-course-scaling')::uuid,       md5('demo-cohort-student-7')::uuid),
  (md5('demo-ss-cp-11')::uuid, md5('demo-course-scaling')::uuid,       md5('demo-cohort-student-11')::uuid),
  (md5('demo-ss-cp-12')::uuid, md5('demo-course-scaling')::uuid,       md5('demo-cohort-student-12')::uuid)
ON CONFLICT DO NOTHING;

INSERT INTO course_phase_participation (course_participation_id, course_phase_id, pass_status, restricted_data, student_readable_data) VALUES
  (md5('demo-ip-cp-2')::uuid,  md5('demo-ip-phase-team')::uuid, 'passed', '{}'::jsonb, '{}'::jsonb),
  (md5('demo-ip-cp-5')::uuid,  md5('demo-ip-phase-team')::uuid, 'passed', '{}'::jsonb, '{}'::jsonb),
  (md5('demo-ip-cp-10')::uuid, md5('demo-ip-phase-team')::uuid, 'passed', '{}'::jsonb, '{}'::jsonb),
  (md5('demo-ss-cp-7')::uuid,  md5('demo-ss-phase-team')::uuid, 'passed', '{}'::jsonb, '{}'::jsonb),
  (md5('demo-ss-cp-11')::uuid, md5('demo-ss-phase-team')::uuid, 'passed', '{}'::jsonb, '{}'::jsonb),
  (md5('demo-ss-cp-12')::uuid, md5('demo-ss-phase-team')::uuid, 'passed', '{}'::jsonb, '{}'::jsonb)
ON CONFLICT (course_participation_id, course_phase_id) DO NOTHING;

-- ---------------------------------------------------------------------------
-- 3) Reset the live application decisions to "pending" (undo a live reject)
-- ---------------------------------------------------------------------------
UPDATE course_phase_participation SET pass_status = 'not_assessed'
WHERE course_phase_id = :'ceo_app_phase'
  AND course_participation_id IN (md5('demo-cohort-cp-6')::uuid, md5('demo-cohort-cp-7')::uuid);

-- ---------------------------------------------------------------------------
-- 4) Application answers (mapped by access_key so they survive question re-ids)
-- ---------------------------------------------------------------------------
-- Mark (course_participation demo-cohort-cp-6) -- answers kept to <= 2 sentences
INSERT INTO application_answer_text (id, application_question_id, course_participation_id, answer)
SELECT md5('demo-ans-mark-'||q.access_key)::uuid, q.id, md5('demo-cohort-cp-6')::uuid,
  CASE q.access_key
    WHEN 'motivation'            THEN 'I''ve connected billions of people and scaled products to planetary size. Leading at that scale is simply what I do best.'
    WHEN 'leadership_philosophy' THEN 'Move fast and build things people love. Everything else is a distraction.'
    WHEN 'greatest_achievement'  THEN 'I turned a dorm-room project into a platform used by a third of humanity. Few products have ever reached that scale.'
    WHEN 'hard_decision'         THEN 'I bet the entire company on mobile almost overnight. It was existential, and it paid off.'
    WHEN 'failure'               THEN 'I underestimated how seriously people take their privacy, and it cost us their trust. I''ve learned that trust is far harder to rebuild than any feature.'
    WHEN 'weakness'              THEN 'I optimize for growth so aggressively that guardrails sometimes come second. I''m working on slowing down where it truly matters.'
    WHEN 'first_90_days'         THEN 'I''d ship relentlessly, cut what isn''t working, and acquire what I can''t outbuild. Then I''d iterate until the metrics move.'
    WHEN 'why_accept'            THEN 'Nobody in this cohort has operated at my scale or under my scrutiny. I''d bring hard-won lessons the others can only theorize about.'
  END
FROM application_question_text q WHERE q.course_phase_id = :'ceo_app_phase'
ON CONFLICT (course_participation_id, application_question_id) DO UPDATE SET answer = EXCLUDED.answer;

INSERT INTO application_answer_multi_select (id, application_question_id, course_participation_id, answer)
SELECT md5('demo-ans-mark-'||q.access_key)::uuid, q.id, md5('demo-cohort-cp-6')::uuid,
  CASE q.access_key
    WHEN 'strengths'     THEN ARRAY['Vision & Strategy','Product','Fundraising']
    WHEN 'industries'    THEN ARRAY['Technology','Media & Entertainment']
    WHEN 'company_stage' THEN ARRAY['Public company']
    WHEN 'risk_appetite' THEN ARRAY['All-in']
  END
FROM application_question_multi_select q WHERE q.course_phase_id = :'ceo_app_phase'
ON CONFLICT (course_participation_id, application_question_id) DO UPDATE SET answer = EXCLUDED.answer;

-- Jeff (course_participation demo-cohort-cp-7)
INSERT INTO application_answer_text (id, application_question_id, course_participation_id, answer)
SELECT md5('demo-ans-jeff-'||q.access_key)::uuid, q.id, md5('demo-cohort-cp-7')::uuid,
  CASE q.access_key
    WHEN 'motivation'            THEN 'I obsess over customers and think in decades, not quarters. Leading a company lets me keep inventing on their behalf.'
    WHEN 'leadership_philosophy' THEN 'It''s always Day 1. The moment you believe you''ve arrived, decline begins.'
    WHEN 'greatest_achievement'  THEN 'I grew a bookstore into the everything store and the backbone of the internet. Customer obsession compounded for over 25 years.'
    WHEN 'hard_decision'         THEN 'I poured billions into infrastructure that wouldn''t pay off for years. It looked reckless, and it defined the company.'
    WHEN 'failure'               THEN 'I''ve launched plenty of flops, from smartphones to auctions. Each taught me that failure and invention are inseparable twins.'
    WHEN 'weakness'              THEN 'I can be impatient with people who defend the status quo. I''m learning that not every disagreement needs to become a fight.'
    WHEN 'first_90_days'         THEN 'I''d reinforce Day 1 thinking and strip out bureaucracy. Then I''d double down on the long-term bets others find too bold.'
    WHEN 'why_accept'            THEN 'I''ve scaled one of the most complex operations on earth. I''d raise the bar for everyone in the room.'
  END
FROM application_question_text q WHERE q.course_phase_id = :'ceo_app_phase'
ON CONFLICT (course_participation_id, application_question_id) DO UPDATE SET answer = EXCLUDED.answer;

INSERT INTO application_answer_multi_select (id, application_question_id, course_participation_id, answer)
SELECT md5('demo-ans-jeff-'||q.access_key)::uuid, q.id, md5('demo-cohort-cp-7')::uuid,
  CASE q.access_key
    WHEN 'strengths'     THEN ARRAY['Vision & Strategy','Operations','Product']
    WHEN 'industries'    THEN ARRAY['Technology','Retail','Space']
    WHEN 'company_stage' THEN ARRAY['Public company']
    WHEN 'risk_appetite' THEN ARRAY['Aggressive']
  END
FROM application_question_multi_select q WHERE q.course_phase_id = :'ceo_app_phase'
ON CONFLICT (course_participation_id, application_question_id) DO UPDATE SET answer = EXCLUDED.answer;

-- ---------------------------------------------------------------------------
-- 5) Instructor notes: wipe Mark's & Jeff's notes, then restore the seed set
-- ---------------------------------------------------------------------------
DELETE FROM note_version WHERE for_note IN (
  SELECT id FROM note WHERE for_student IN (md5('demo-cohort-student-6')::uuid, md5('demo-cohort-student-7')::uuid));
DELETE FROM note WHERE for_student IN (md5('demo-cohort-student-6')::uuid, md5('demo-cohort-student-7')::uuid);

-- tags (idempotent by unique name)
-- Tags model actionable categories you can group the student table by
-- (not comment sentiment). Drop the old sentiment tags if they linger.
DELETE FROM note_tag WHERE name IN ('Privacy Concern', 'Strength');
INSERT INTO note_tag (id, name, color) VALUES
  (md5('demo-tag-tutor')::uuid,     'Tutor Recommendation', 'green'),
  (md5('demo-tag-interview')::uuid, 'Interview Shortlist',   'blue'),
  (md5('demo-tag-followup')::uuid,  'Follow-up',             'yellow')
ON CONFLICT (name) DO NOTHING;

-- co-lecturers (fictional, simple names): Prof. Anna Weber, Prof. Ben Klein
-- Note A (Weber) -- edited once, so it carries a 2-version history
INSERT INTO note (id, for_student, author, author_name, author_email, date_created) VALUES
  (md5('demo-note-mark-1')::uuid, md5('demo-cohort-student-6')::uuid,
   md5('demo-colecturer-weber')::uuid, 'Prof. Anna Weber', 'anna.weber@tum.de',
   TIMESTAMPTZ '2026-08-08 09:00+02'),
  (md5('demo-note-mark-2')::uuid, md5('demo-cohort-student-6')::uuid,
   md5('demo-colecturer-klein')::uuid, 'Prof. Ben Klein', 'ben.klein@tum.de',
   TIMESTAMPTZ '2026-08-09 11:15+02'),
  (md5('demo-note-mark-3')::uuid, md5('demo-cohort-student-6')::uuid,
   md5('demo-colecturer-weber')::uuid, 'Prof. Anna Weber', 'anna.weber@tum.de',
   TIMESTAMPTZ '2026-08-09 16:45+02');

INSERT INTO note_version (id, for_note, version_number, content, date_created) VALUES
  -- Note A: v1 then edited to v2 (current) -- short, one-line comments
  (md5('demo-note-mark-1-v1')::uuid, md5('demo-note-mark-1')::uuid, 1,
   'Great vision, but concerns about how he handles user privacy.',
   TIMESTAMPTZ '2026-08-08 09:00+02'),
  (md5('demo-note-mark-1-v2')::uuid, md5('demo-note-mark-1')::uuid, 2,
   'Brilliant at scale, but the privacy problems keep coming back.',
   TIMESTAMPTZ '2026-08-10 14:30+02'),
  -- Note B
  (md5('demo-note-mark-2-v1')::uuid, md5('demo-note-mark-2')::uuid, 1,
   'Failed the Privacy Seminar; puts growth before compliance.',
   TIMESTAMPTZ '2026-08-09 11:15+02'),
  -- Note C
  (md5('demo-note-mark-3-v1')::uuid, md5('demo-note-mark-3')::uuid, 1,
   'One of the strongest performers in Scaling Startups.',
   TIMESTAMPTZ '2026-08-09 16:45+02');

-- Mark's seed notes intentionally carry NO tags for now (plain comments).
-- The tags above still exist and can be applied live during the demo
-- (e.g. Tutor Recommendation on Jeff), then grouped in the student table.

COMMIT;

-- verification --------------------------------------------------------------
SELECT 'mark application status' AS check, pass_status::text AS value
FROM course_phase_participation WHERE course_participation_id = md5('demo-cohort-cp-6')::uuid AND course_phase_id = :'ceo_app_phase'
UNION ALL SELECT 'mark past courses', count(*)::text FROM course_participation WHERE student_id = md5('demo-cohort-student-6')::uuid AND course_id <> :'ceo_course'
UNION ALL SELECT 'mark notes', count(*)::text FROM note WHERE for_student = md5('demo-cohort-student-6')::uuid AND date_deleted IS NULL
UNION ALL SELECT 'mark answers', count(*)::text FROM application_answer_text WHERE course_participation_id = md5('demo-cohort-cp-6')::uuid
UNION ALL SELECT 'jeff answers',  count(*)::text FROM application_answer_text WHERE course_participation_id = md5('demo-cohort-cp-7')::uuid;
