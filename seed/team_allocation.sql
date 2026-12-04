-- PROMPT demo seed: team_allocation database.
--
-- The Team Allocation phase of iPraktikumDemo
-- (f0000004-0000-0000-0000-000000000004): the matching setup, the skills and
-- teams a lecturer configures, the student survey responses, and the saved and
-- published allocation.
--
-- Deleting the teams and skills cascades the survey responses, allocations,
-- tutors and exclusions that hang off them. The matching tables only point at a
-- team with ON DELETE SET NULL (or not at all), so every block deletes them by
-- phase. Student names are denormalized copies of the core `student` rows and no
-- foreign key keeps them in sync.
--
-- The seed runs after the migrations, so it writes the matching rows that
-- migration 0012 derives from existing allocations itself: a draft equal to the
-- allocations, a workspace that counts as saved and published, and the published
-- placements students read.

DELETE FROM matching_draft WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';
DELETE FROM matching_exclusion WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';
DELETE FROM matching_constraint WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';
DELETE FROM matching_workspace WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';
DELETE FROM matching_config WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';
DELETE FROM waitlist WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';
DELETE FROM published_placement WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';
DELETE FROM publish_mail WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';
DELETE FROM team WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';
DELETE FROM skill WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';
DELETE FROM survey_timeframe WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';
DELETE FROM tease_workspace WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';

-- Preference-based matching: every student ranks every team and rates the skills, there is no
-- waitlist. The fixed lot seed keeps the lot order of a reseeded demo stable.
INSERT INTO matching_config (course_phase_id, survey_enabled, preference_mode, top_k, skills_enabled, preference_weight, constraint_weight, waitlist_allowed, seat_priority, lot_seed, show_waitlist_position, level_source, card_attributes, time_limit_seconds, updated_at)
    VALUES ('f0000004-0000-0000-0000-000000000004', true, 'all', 3, true, 60, 60, false, 'level', 20260401, true, 'assessment', ARRAY['studyProgram', 'semester'], 20, '2026-03-25 09:00:00+00');

-- Both teams take two to four students, a hard bound.
INSERT INTO team (id, name, course_phase_id, min_size, max_size)
    VALUES ('3a000001-0000-0000-0000-000000000001', 'Team Kepler', 'f0000004-0000-0000-0000-000000000004', 2, 4),
           ('3a000002-0000-0000-0000-000000000002', 'Team Hubble', 'f0000004-0000-0000-0000-000000000004', 2, 4);

INSERT INTO skill (id, course_phase_id, name)
    VALUES ('3b000001-0000-0000-0000-000000000001', 'f0000004-0000-0000-0000-000000000004', 'Swift'),
           ('3b000002-0000-0000-0000-000000000002', 'f0000004-0000-0000-0000-000000000004', 'UI/UX Design'),
           ('3b000003-0000-0000-0000-000000000003', 'f0000004-0000-0000-0000-000000000004', 'Backend');

-- Project constraints, set with the teams: Team Kepler needs a strong Swift developer (hard), Team
-- Hubble would like a strong designer (soft). Both hold in the published allocation.
INSERT INTO matching_constraint (id, course_phase_id, team_ids, attribute_key, operator, attribute_value, min_count, max_count, hard, weight, origin, active, created_at)
    VALUES ('3d000001-0000-0000-0000-000000000001', 'f0000004-0000-0000-0000-000000000004', ARRAY['3a000001-0000-0000-0000-000000000001']::uuid[], 'skill:3b000001-0000-0000-0000-000000000001', 'gte', '4', 1, NULL, true, 10, 'project', true, '2026-03-25 09:05:00+00'),
           ('3d000002-0000-0000-0000-000000000002', 'f0000004-0000-0000-0000-000000000004', ARRAY['3a000002-0000-0000-0000-000000000002']::uuid[], 'skill:3b000002-0000-0000-0000-000000000002', 'gte', '4', 1, NULL, false, 20, 'project', true, '2026-03-25 09:06:00+00');

INSERT INTO survey_timeframe (course_phase_id, survey_start, survey_deadline)
    VALUES ('f0000004-0000-0000-0000-000000000004', '2026-04-01 08:00:00+00', '2026-04-06 23:59:00+00');

-- Every student but David Doerr ranked both teams (1 = first choice). David did not submit the
-- survey, so the lecturer views show one open submission.
INSERT INTO student_team_preference_response (course_participation_id, team_id, preference)
    VALUES ('cd000001-0000-0000-0000-000000000001', '3a000001-0000-0000-0000-000000000001', 1),
           ('cd000001-0000-0000-0000-000000000001', '3a000002-0000-0000-0000-000000000002', 2),
           ('cd000002-0000-0000-0000-000000000002', '3a000001-0000-0000-0000-000000000001', 2),
           ('cd000002-0000-0000-0000-000000000002', '3a000002-0000-0000-0000-000000000002', 1),
           ('cd000003-0000-0000-0000-000000000003', '3a000001-0000-0000-0000-000000000001', 1),
           ('cd000003-0000-0000-0000-000000000003', '3a000002-0000-0000-0000-000000000002', 2),
           ('cd000004-0000-0000-0000-000000000004', '3a000001-0000-0000-0000-000000000001', 2),
           ('cd000004-0000-0000-0000-000000000004', '3a000002-0000-0000-0000-000000000002', 1),
           ('cd000005-0000-0000-0000-000000000005', '3a000001-0000-0000-0000-000000000001', 1),
           ('cd000005-0000-0000-0000-000000000005', '3a000002-0000-0000-0000-000000000002', 2);

INSERT INTO student_skill_response (course_participation_id, skill_id, skill_level)
    VALUES ('cd000001-0000-0000-0000-000000000001', '3b000001-0000-0000-0000-000000000001', 'very_good'),
           ('cd000001-0000-0000-0000-000000000001', '3b000002-0000-0000-0000-000000000002', 'ok'),
           ('cd000001-0000-0000-0000-000000000001', '3b000003-0000-0000-0000-000000000003', 'good'),
           ('cd000002-0000-0000-0000-000000000002', '3b000001-0000-0000-0000-000000000001', 'good'),
           ('cd000002-0000-0000-0000-000000000002', '3b000002-0000-0000-0000-000000000002', 'very_good'),
           ('cd000002-0000-0000-0000-000000000002', '3b000003-0000-0000-0000-000000000003', 'bad'),
           ('cd000003-0000-0000-0000-000000000003', '3b000001-0000-0000-0000-000000000001', 'ok'),
           ('cd000003-0000-0000-0000-000000000003', '3b000002-0000-0000-0000-000000000002', 'good'),
           ('cd000003-0000-0000-0000-000000000003', '3b000003-0000-0000-0000-000000000003', 'ok'),
           ('cd000004-0000-0000-0000-000000000004', '3b000001-0000-0000-0000-000000000001', 'bad'),
           ('cd000004-0000-0000-0000-000000000004', '3b000002-0000-0000-0000-000000000002', 'ok'),
           ('cd000004-0000-0000-0000-000000000004', '3b000003-0000-0000-0000-000000000003', 'very_good'),
           ('cd000005-0000-0000-0000-000000000005', '3b000001-0000-0000-0000-000000000001', 'very_good'),
           ('cd000005-0000-0000-0000-000000000005', '3b000002-0000-0000-0000-000000000002', 'very_bad'),
           ('cd000005-0000-0000-0000-000000000005', '3b000003-0000-0000-0000-000000000003', 'good');

-- The saved allocation. This is what the Assessment, Presentation and
-- Certificate phases read back through the teamAllocation / teams DTOs.
INSERT INTO allocations (id, course_participation_id, team_id, course_phase_id, student_first_name, student_last_name, created_at, updated_at)
    VALUES ('3c000001-0000-0000-0000-000000000001', 'cd000001-0000-0000-0000-000000000001', '3a000001-0000-0000-0000-000000000001', 'f0000004-0000-0000-0000-000000000004', 'Stan', 'Stan', '2026-04-08 10:00:00', '2026-04-08 10:00:00'),
           ('3c000002-0000-0000-0000-000000000002', 'cd000003-0000-0000-0000-000000000003', '3a000001-0000-0000-0000-000000000001', 'f0000004-0000-0000-0000-000000000004', 'Alice', 'Anderson', '2026-04-08 10:00:00', '2026-04-08 10:00:00'),
           ('3c000003-0000-0000-0000-000000000003', 'cd000005-0000-0000-0000-000000000005', '3a000001-0000-0000-0000-000000000001', 'f0000004-0000-0000-0000-000000000004', 'Carla', 'Chen', '2026-04-08 10:00:00', '2026-04-08 10:00:00'),
           ('3c000004-0000-0000-0000-000000000004', 'cd000002-0000-0000-0000-000000000002', '3a000002-0000-0000-0000-000000000002', 'f0000004-0000-0000-0000-000000000004', 'Selma', 'Second', '2026-04-08 10:00:00', '2026-04-08 10:00:00'),
           ('3c000005-0000-0000-0000-000000000005', 'cd000004-0000-0000-0000-000000000004', '3a000002-0000-0000-0000-000000000002', 'f0000004-0000-0000-0000-000000000004', 'Bruno', 'Baumann', '2026-04-08 10:00:00', '2026-04-08 10:00:00'),
           ('3c000006-0000-0000-0000-000000000006', 'cd000006-0000-0000-0000-000000000006', '3a000002-0000-0000-0000-000000000002', 'f0000004-0000-0000-0000-000000000004', 'David', 'Doerr', '2026-04-08 10:00:00', '2026-04-08 10:00:00');

-- The matching that produced it: a run placed everyone on 2026-04-08, the lecturer saved and then
-- published the result, and every placed student got the publish mail. The draft equals the saved
-- state, so the matching page opens on "Published" without unsaved changes.
INSERT INTO matching_draft (course_phase_id, course_participation_id, team_id, changed_version, change_source, updated_at)
SELECT course_phase_id, course_participation_id, team_id, 1, 'run', '2026-04-08 09:30:00+00'
FROM allocations
WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';

INSERT INTO matching_workspace (course_phase_id, version, saved_version, last_saved_at, published, last_published_at, last_run_at, constraints_changed_at)
    VALUES ('f0000004-0000-0000-0000-000000000004', 1, 1, '2026-04-08 10:00:00+00', true, '2026-04-08 10:05:00+00', '2026-04-08 09:30:00+00', '2026-03-25 09:06:00+00');

INSERT INTO published_placement (course_phase_id, course_participation_id, team_id, student_first_name, student_last_name, published_at)
SELECT course_phase_id, course_participation_id, team_id, student_first_name, student_last_name, '2026-04-08 10:05:00+00'
FROM allocations
WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';

INSERT INTO publish_mail (course_phase_id, course_participation_id, publish_id, placement, claimed_at)
SELECT course_phase_id, course_participation_id, '3e000001-0000-0000-0000-000000000001', 'team:' || team_id, '2026-04-08 10:05:00+00'
FROM allocations
WHERE course_phase_id = 'f0000004-0000-0000-0000-000000000004';

-- The tutors the Assessment phase reads with the teams: Team Kepler has two, so
-- its students evaluate both.
INSERT INTO tutor (course_phase_id, course_participation_id, first_name, last_name, team_id, university_login)
    VALUES ('f0000004-0000-0000-0000-000000000004', 'cd000009-0000-0000-0000-000000000009', 'Greta', 'Graf', '3a000001-0000-0000-0000-000000000001', 'gr07tum'),
           ('f0000004-0000-0000-0000-000000000004', 'cd000010-0000-0000-0000-000000000010', 'Hannes', 'Huber', '3a000002-0000-0000-0000-000000000002', 'ha08tum'),
           ('f0000004-0000-0000-0000-000000000004', 'cd000011-0000-0000-0000-000000000011', 'Ida', 'Imhof', '3a000001-0000-0000-0000-000000000001', 'id09tum');

-- The standalone Team Allocation phases of iPraktikumFull behind the e2e tutor
-- specs carry an allocation that counts as saved and published, like a phase
-- migrated from TEASE: students read their team from the published placements.
DELETE FROM matching_draft WHERE course_phase_id IN ('b3000004-0000-0000-0000-000000000004', 'b3000005-0000-0000-0000-000000000005');
DELETE FROM matching_exclusion WHERE course_phase_id IN ('b3000004-0000-0000-0000-000000000004', 'b3000005-0000-0000-0000-000000000005');
DELETE FROM matching_constraint WHERE course_phase_id IN ('b3000004-0000-0000-0000-000000000004', 'b3000005-0000-0000-0000-000000000005');
DELETE FROM matching_workspace WHERE course_phase_id IN ('b3000004-0000-0000-0000-000000000004', 'b3000005-0000-0000-0000-000000000005');
DELETE FROM matching_config WHERE course_phase_id IN ('b3000004-0000-0000-0000-000000000004', 'b3000005-0000-0000-0000-000000000005');
DELETE FROM waitlist WHERE course_phase_id IN ('b3000004-0000-0000-0000-000000000004', 'b3000005-0000-0000-0000-000000000005');
DELETE FROM published_placement WHERE course_phase_id IN ('b3000004-0000-0000-0000-000000000004', 'b3000005-0000-0000-0000-000000000005');
DELETE FROM publish_mail WHERE course_phase_id IN ('b3000004-0000-0000-0000-000000000004', 'b3000005-0000-0000-0000-000000000005');

-- b3000004-0000-0000-0000-000000000004: three teams feed the Assessment Tutor
-- Scope phase. course-editor (login co69edt) is a project lead of Team Lovelace
-- and Team Turing, but not of Team Hamilton, and a coach tutors Team Lovelace
-- too. New Test user stays unallocated.
DELETE FROM team WHERE course_phase_id = 'b3000004-0000-0000-0000-000000000004';

INSERT INTO team (id, name, course_phase_id)
    VALUES ('3a000003-0000-0000-0000-000000000003', 'Team Lovelace', 'b3000004-0000-0000-0000-000000000004'),
           ('3a000004-0000-0000-0000-000000000004', 'Team Turing', 'b3000004-0000-0000-0000-000000000004'),
           ('3a000006-0000-0000-0000-000000000006', 'Team Hamilton', 'b3000004-0000-0000-0000-000000000004');

INSERT INTO allocations (id, course_participation_id, team_id, course_phase_id, student_first_name, student_last_name)
    VALUES ('3c000007-0000-0000-0000-000000000007', 'a0000001-0000-0000-0000-000000000001', '3a000003-0000-0000-0000-000000000003', 'b3000004-0000-0000-0000-000000000004', 'Stan', 'Stan'),
           ('3c000008-0000-0000-0000-000000000008', 'ca000008-0000-4000-8000-000000000008', '3a000003-0000-0000-0000-000000000003', 'b3000004-0000-0000-0000-000000000004', 'Selma', 'Second'),
           ('3c000009-0000-0000-0000-000000000009', 'a0000002-0000-0000-0000-000000000002', '3a000004-0000-0000-0000-000000000004', 'b3000004-0000-0000-0000-000000000004', 'Niclas', 'Heun'),
           ('3c00000a-0000-0000-0000-00000000000a', 'a0000004-0000-0000-0000-000000000004', '3a000006-0000-0000-0000-000000000006', 'b3000004-0000-0000-0000-000000000004', 'Test', 'Test');

-- One row per (tutor, team): the project lead appears once for each team they lead.
INSERT INTO tutor (course_phase_id, course_participation_id, first_name, last_name, team_id, university_login)
    VALUES ('b3000004-0000-0000-0000-000000000004', 'a0000005-0000-0000-0000-000000000005', 'Eduard', 'Eduard', '3a000003-0000-0000-0000-000000000003', 'co69edt'),
           ('b3000004-0000-0000-0000-000000000004', 'a0000005-0000-0000-0000-000000000005', 'Eduard', 'Eduard', '3a000004-0000-0000-0000-000000000004', 'co69edt'),
           ('b3000004-0000-0000-0000-000000000004', 'ce000001-0000-4000-8000-000000000001', 'Carla', 'Coach', '3a000003-0000-0000-0000-000000000003', 'cc12oac');

-- b3000005-0000-0000-0000-000000000005: behind the e2e spec for an editor who
-- tutors no team: its only tutor is Max Mustermann, so course-editor is denied.
DELETE FROM team WHERE course_phase_id = 'b3000005-0000-0000-0000-000000000005';

INSERT INTO team (id, name, course_phase_id)
    VALUES ('3a000005-0000-0000-0000-000000000005', 'Team Hopper', 'b3000005-0000-0000-0000-000000000005');

INSERT INTO allocations (id, course_participation_id, team_id, course_phase_id, student_first_name, student_last_name)
    VALUES ('3c00000b-0000-0000-0000-00000000000b', 'a0000001-0000-0000-0000-000000000001', '3a000005-0000-0000-0000-000000000005', 'b3000005-0000-0000-0000-000000000005', 'Stan', 'Stan');

INSERT INTO tutor (course_phase_id, course_participation_id, first_name, last_name, team_id, university_login)
    VALUES ('b3000005-0000-0000-0000-000000000005', 'a0000005-0000-0000-0000-000000000005', 'Max', 'Mustermann', '3a000005-0000-0000-0000-000000000005', 'mu12ste');

-- The rows migration 0012 creates for both phases.
INSERT INTO matching_draft (course_phase_id, course_participation_id, team_id, change_source)
SELECT course_phase_id, course_participation_id, team_id, 'migration'
FROM allocations
WHERE course_phase_id IN ('b3000004-0000-0000-0000-000000000004', 'b3000005-0000-0000-0000-000000000005');

INSERT INTO published_placement (course_phase_id, course_participation_id, team_id, student_first_name, student_last_name, published_at)
SELECT course_phase_id, course_participation_id, team_id, student_first_name, student_last_name, updated_at::timestamptz
FROM allocations
WHERE course_phase_id IN ('b3000004-0000-0000-0000-000000000004', 'b3000005-0000-0000-0000-000000000005');

INSERT INTO matching_workspace (course_phase_id, version, saved_version, last_saved_at, published, last_published_at)
SELECT course_phase_id, 1, 1, MAX(updated_at)::timestamptz, true, MAX(updated_at)::timestamptz
FROM allocations
WHERE course_phase_id IN ('b3000004-0000-0000-0000-000000000004', 'b3000005-0000-0000-0000-000000000005')
GROUP BY course_phase_id;
