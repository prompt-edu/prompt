-- =============================================================================
-- PROMPT 2.0 -- thesis live-demo seed: base student cohort (famous tech people)
-- =============================================================================
-- Creates a fixed cohort of 20 dummy students, enrolls them in the demo course
-- and adds them to the Application phase so they appear in the lecturer view.
--
-- For fun / recognizability the cohort is made up of well-known tech figures.
-- Handy for the deletion demo: "delete Tim Cook" reads better than "delete
-- student 27".
--
-- This is the ONE-TIME base data for the demo. It is deliberately separate from
-- the per-demo data (instructor notes / exports / deletion requests) that gets
-- wiped by the deletion feature and re-seeded before each run.
--
-- Idempotent: deterministic UUIDs + ON CONFLICT DO NOTHING, so re-running only
-- fills in whatever is missing. Adjust :student_count and re-run to grow/shrink.
--
-- Target (local dev):
--   course           iPraktikum (ios2627)  6349ea84-3708-4a62-8e7e-47c7ef69f1bc
--   application phase Application (initial) 3ae5c884-3c4d-4630-bbce-c3cc524df8fb
--
-- Run:
--   docker exec -i prompt-db psql -U prompt-postgres -d prompt < demo/seed_demo_cohort.sql
-- =============================================================================

\set student_count 20

BEGIN;

CREATE TEMP TABLE demo_cohort ON COMMIT DROP AS
WITH cfg AS (
  SELECT
    '6349ea84-3708-4a62-8e7e-47c7ef69f1bc'::uuid AS course_id,
    '3ae5c884-3c4d-4630-bbce-c3cc524df8fb'::uuid AS application_phase_id
),
people AS (
  SELECT * FROM (VALUES
    ( 1, 'Tim',      'Cook',       'male'),
    ( 2, 'Jensen',   'Huang',      'male'),
    ( 3, 'Satya',    'Nadella',    'male'),
    ( 4, 'Sundar',   'Pichai',     'male'),
    ( 5, 'Elon',     'Musk',       'male'),
    ( 6, 'Mark',     'Zuckerberg', 'male'),
    ( 7, 'Jeff',     'Bezos',      'male'),
    ( 8, 'Bill',     'Gates',      'male'),
    ( 9, 'Steve',    'Wozniak',    'male'),
    (10, 'Sam',      'Altman',     'male'),
    (11, 'Larry',    'Page',       'male'),
    (12, 'Sergey',   'Brin',       'male'),
    (13, 'Lisa',     'Su',         'female'),
    (14, 'Larry',    'Ellison',    'male'),
    (15, 'Michael',  'Dell',       'male'),
    (16, 'Jack',     'Dorsey',     'male'),
    (17, 'Steve',    'Ballmer',    'male'),
    (18, 'Linus',    'Torvalds',   'male'),
    (19, 'Grace',    'Hopper',     'female'),
    (20, 'Ada',      'Lovelace',   'female')
  ) AS t(n, first_name, last_name, gender)
),
meta AS (
  SELECT
    ARRAY['DE','DE','DE','US','US','GB','IN','CN','FR','IT','ES','TR','CH','AT','PL']::text[] AS nationalities,
    ARRAY['Informatics','Information Systems','Games Engineering',
          'Data Engineering and Analytics','Mathematics','Electrical Engineering']::text[] AS programs
),
gen AS (
  SELECT
    pe.n,
    md5('demo-cohort-student-' || pe.n)::uuid AS student_id,
    md5('demo-cohort-cp-'      || pe.n)::uuid AS course_participation_id,
    (SELECT course_id            FROM cfg) AS course_id,
    (SELECT application_phase_id FROM cfg) AS application_phase_id,
    pe.first_name,
    pe.last_name,
    pe.gender::gender AS gender,
    -- TUM-style login aa00aaa; unique via the two-digit n, all-letter suffix from md5
    'ge' || to_char(pe.n, 'FM00')
         || translate(substr(md5('login' || pe.n), 1, 3), '0123456789', 'abcdefghij') AS university_login,
    -- 8-digit matriculation starting with 0 (037000NN), disjoint from existing data
    '037' || to_char(pe.n, 'FM00000')                                    AS matriculation_number,
    m.nationalities[1 + ((pe.n - 1) % array_length(m.nationalities, 1))] AS nationality,
    m.programs     [1 + ((pe.n - 1) % array_length(m.programs, 1))]      AS study_program,
    (CASE WHEN pe.n % 4 = 0 THEN 'master' ELSE 'bachelor' END)::study_degree AS study_degree,
    1 + (pe.n % 7)                                                       AS current_semester
  FROM people pe
  CROSS JOIN meta m
  WHERE pe.n <= :student_count
)
SELECT gen.*,
  -- firstname.lastname@mytum.de (spaces stripped)
  replace(lower(first_name), ' ', '') || '.' || replace(lower(last_name), ' ', '') || '@mytum.de' AS email
FROM gen;

-- 1) students
INSERT INTO student
  (id, first_name, last_name, email, matriculation_number, university_login,
   has_university_account, gender, nationality, study_program, study_degree, current_semester)
SELECT
  student_id, first_name, last_name, email, matriculation_number, university_login,
  true, gender, nationality, study_program, study_degree, current_semester
FROM demo_cohort
ON CONFLICT DO NOTHING;

-- 2) enroll in the course
INSERT INTO course_participation (id, course_id, student_id)
SELECT course_participation_id, course_id, student_id
FROM demo_cohort
ON CONFLICT DO NOTHING;

-- 3) add to the Application phase (shows up in the lecturer application view)
INSERT INTO course_phase_participation
  (course_participation_id, course_phase_id, pass_status, restricted_data, student_readable_data)
SELECT course_participation_id, application_phase_id, 'not_assessed', '{}'::jsonb, '{}'::jsonb
FROM demo_cohort
ON CONFLICT DO NOTHING;

COMMIT;

-- verification
SELECT
  (SELECT count(*) FROM course_participation
     WHERE course_id = '6349ea84-3708-4a62-8e7e-47c7ef69f1bc')                       AS enrolled,
  (SELECT count(*) FROM course_phase_participation
     WHERE course_phase_id = '3ae5c884-3c4d-4630-bbce-c3cc524df8fb')                 AS in_application_phase;
