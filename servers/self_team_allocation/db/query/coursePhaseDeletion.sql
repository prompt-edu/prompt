-- name: DeleteTeamsByCoursePhase :exec
-- assignments and tutor are removed by their ON DELETE CASCADE on (team_id, course_phase_id).
DELETE
FROM team
WHERE course_phase_id = $1;

-- name: DeleteTimeframeByCoursePhase :exec
DELETE
FROM timeframe
WHERE course_phase_id = $1;
