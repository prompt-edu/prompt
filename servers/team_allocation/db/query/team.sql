-- name: GetTeamsByCoursePhase :many
SELECT *
FROM team
WHERE course_phase_id = $1
ORDER BY name;


-- name: GetTeamByCoursePhaseAndTeamID :one
-- ensuring to get only teams in the authenticated course_phase
SELECT *
FROM team
WHERE id = $1
  AND course_phase_id = $2;

-- name: CreateTeam :exec
INSERT INTO team (id, name, course_phase_id, min_size, max_size, description)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: UpdateTeam :exec
-- ensuring to update only teams in the authenticated course_phase
-- A missing description keeps the current one.
UPDATE team
SET name        = $3,
    min_size    = $4,
    max_size    = $5,
    description = COALESCE(sqlc.narg(description), description)
WHERE id = $1
  AND course_phase_id = $2;

-- name: DeleteTeam :exec
-- ensuring to delete only teams in the authenticated course_phase
DELETE
FROM team
WHERE id = $1
  AND course_phase_id = $2;

-- name: GetTeamsWithMembers :many
SELECT t.id,
       t.name,
       t.min_size,
       t.max_size,
       t.description,
       COALESCE(members.team_members, '[]'::jsonb) AS team_members,
       COALESCE(tutors.team_tutors, '[]'::jsonb)   AS team_tutors
FROM team t
         LEFT JOIN LATERAL (
    SELECT jsonb_agg(
                   jsonb_build_object(
                           'id', a.course_participation_id,
                           'firstName', a.student_first_name,
                           'lastName', a.student_last_name
                   )
                   ORDER BY a.student_first_name
           ) AS team_members
    FROM allocations a
    WHERE a.team_id = t.id
    ) members ON TRUE
         LEFT JOIN LATERAL (
    SELECT jsonb_agg(
                   jsonb_build_object(
                           'id', tu.course_participation_id,
                           'firstName', tu.first_name,
                           'lastName', tu.last_name
                   )
                   ORDER BY tu.first_name
           ) AS team_tutors
    FROM tutor tu
    WHERE tu.team_id = t.id
    ) tutors ON TRUE
WHERE t.course_phase_id = $1
ORDER BY t.name;

-- name: GetTeamsWithPublishedMembers :many
-- What a student sees: the members as of the last publish, never the saved or draft state.
SELECT t.id,
       t.name,
       t.min_size,
       t.max_size,
       t.description,
       COALESCE(members.team_members, '[]'::jsonb) AS team_members,
       COALESCE(tutors.team_tutors, '[]'::jsonb)   AS team_tutors
FROM team t
         LEFT JOIN LATERAL (
    SELECT jsonb_agg(
                   jsonb_build_object(
                           'id', p.course_participation_id,
                           'firstName', p.student_first_name,
                           'lastName', p.student_last_name
                   )
                   ORDER BY p.student_first_name
           ) AS team_members
    FROM published_placement p
    WHERE p.team_id = t.id
    ) members ON TRUE
         LEFT JOIN LATERAL (
    SELECT jsonb_agg(
                   jsonb_build_object(
                           'id', tu.course_participation_id,
                           'firstName', tu.first_name,
                           'lastName', tu.last_name
                   )
                   ORDER BY tu.first_name
           ) AS team_tutors
    FROM tutor tu
    WHERE tu.team_id = t.id
    ) tutors ON TRUE
WHERE t.course_phase_id = $1
ORDER BY t.name;

-- name: GetTeamsByCoursePhaseForUpdate :many
SELECT *
FROM team
WHERE course_phase_id = $1
ORDER BY name
FOR UPDATE;

-- name: TeamHasSavedOrPublishedMembers :one
-- Scoped to the phase, so a team id of another phase reveals nothing
SELECT (EXISTS (SELECT 1 FROM allocations a WHERE a.team_id = @team_id AND a.course_phase_id = @course_phase_id)
    OR EXISTS (SELECT 1 FROM published_placement p WHERE p.team_id = @team_id AND p.course_phase_id = @course_phase_id))::boolean AS has_members;
