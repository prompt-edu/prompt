-- =============================================================================
-- PROMPT 2.0 -- thesis live-demo RESET : team-allocation service DB
-- =============================================================================
-- Gives Mark (and a few cohort teammates) a real team in the Team Allocation
-- phase of his two past courses, so the team-allocation StudentDetail component
-- renders in his student-history view.
--
-- Runs against the TEAM ALLOCATION database (container prompt-db-team-allocation).
-- Wipe-and-reinsert by course_phase_id, so it self-heals. Idempotent.
--
-- Prereqs: reset_demo.sql (core) must have created the history courses + team
-- phases and enrolled Mark + teammates in those team phases.
--
-- Run: docker exec -i prompt-db-team-allocation psql -U prompt-postgres -d prompt < demo/reset_teams.sql
-- =============================================================================

BEGIN;

DELETE FROM allocations WHERE course_phase_id IN (md5('demo-ip-phase-team')::uuid, md5('demo-ss-phase-team')::uuid);
DELETE FROM tutor       WHERE course_phase_id IN (md5('demo-ip-phase-team')::uuid, md5('demo-ss-phase-team')::uuid);
DELETE FROM team        WHERE course_phase_id IN (md5('demo-ip-phase-team')::uuid, md5('demo-ss-phase-team')::uuid);

INSERT INTO team (id, name, course_phase_id) VALUES
  (md5('demo-ip-team')::uuid, 'Team Cambridge', md5('demo-ip-phase-team')::uuid),
  (md5('demo-ss-team')::uuid, 'Team Unicorn',   md5('demo-ss-phase-team')::uuid);

INSERT INTO allocations (id, course_participation_id, team_id, course_phase_id, student_first_name, student_last_name) VALUES
  -- Privacy Seminar -> Team Cambridge
  (md5('demo-ip-alloc-mark')::uuid,   md5('demo-ip-cp-mark')::uuid, md5('demo-ip-team')::uuid, md5('demo-ip-phase-team')::uuid, 'Mark',  'Zuckerberg'),
  (md5('demo-ip-alloc-jensen')::uuid, md5('demo-ip-cp-2')::uuid,    md5('demo-ip-team')::uuid, md5('demo-ip-phase-team')::uuid, 'Jensen','Huang'),
  (md5('demo-ip-alloc-elon')::uuid,   md5('demo-ip-cp-5')::uuid,    md5('demo-ip-team')::uuid, md5('demo-ip-phase-team')::uuid, 'Elon',  'Musk'),
  (md5('demo-ip-alloc-sam')::uuid,    md5('demo-ip-cp-10')::uuid,   md5('demo-ip-team')::uuid, md5('demo-ip-phase-team')::uuid, 'Sam',   'Altman'),
  -- Scaling Startups -> Team Unicorn
  (md5('demo-ss-alloc-mark')::uuid,   md5('demo-ss-cp-mark')::uuid, md5('demo-ss-team')::uuid, md5('demo-ss-phase-team')::uuid, 'Mark',  'Zuckerberg'),
  (md5('demo-ss-alloc-jeff')::uuid,   md5('demo-ss-cp-7')::uuid,    md5('demo-ss-team')::uuid, md5('demo-ss-phase-team')::uuid, 'Jeff',  'Bezos'),
  (md5('demo-ss-alloc-larry')::uuid,  md5('demo-ss-cp-11')::uuid,   md5('demo-ss-team')::uuid, md5('demo-ss-phase-team')::uuid, 'Larry', 'Page'),
  (md5('demo-ss-alloc-sergey')::uuid, md5('demo-ss-cp-12')::uuid,   md5('demo-ss-team')::uuid, md5('demo-ss-phase-team')::uuid, 'Sergey','Brin');

INSERT INTO tutor (course_phase_id, course_participation_id, first_name, last_name, team_id) VALUES
  (md5('demo-ip-phase-team')::uuid, md5('demo-ip-tutor')::uuid, 'Alan',  'Turing', md5('demo-ip-team')::uuid),
  (md5('demo-ss-phase-team')::uuid, md5('demo-ss-tutor')::uuid, 'Ada',   'Byron',  md5('demo-ss-team')::uuid);

COMMIT;

SELECT t.name AS team, count(a.id) AS members
FROM team t LEFT JOIN allocations a ON a.team_id = t.id
WHERE t.course_phase_id IN (md5('demo-ip-phase-team')::uuid, md5('demo-ss-phase-team')::uuid)
GROUP BY t.name;
