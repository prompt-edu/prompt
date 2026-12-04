-- name: GetStudentSkillResponseByCourseParticipationIDs :many
SELECT sr.*, s.*
FROM student_skill_response sr, skill s
WHERE s.id = sr.skill_id
AND sr.course_participation_id = ANY($1::uuid[]);

-- name: GetAllocationByCourseParticipationIDs :many
SELECT a.*, t.*
FROM allocations a, team t
WHERE a.course_participation_id = ANY($1::uuid[])
AND a.team_id = t.id;

-- name: GetStudentTeamPreferenceResponseByCourseParticipationIDs :many
SELECT spr.*, t.*
FROM student_team_preference_response spr, team t
WHERE course_participation_id = ANY($1::uuid[])
AND spr.team_id = t.id;

-- name: GetTutorByCourseParticipationIDs :many
SELECT t.*
FROM tutor t
WHERE t.course_participation_id = ANY($1::uuid[]);

-- name: DeleteAllocationsByCourseParticipationIDs :exec
DELETE FROM allocations
WHERE course_participation_id = ANY($1::uuid[]);

-- name: DeleteStudentTeamPreferenceResponseByCourseParticipationIDs :exec
DELETE FROM student_team_preference_response
WHERE course_participation_id = ANY($1::uuid[]);

-- name: DeleteStudentSkillResponseByCourseParticipationIDs :exec
DELETE FROM student_skill_response
WHERE course_participation_id = ANY($1::uuid[]);

-- name: DeleteTutorByCourseParticipationIDs :exec
DELETE FROM tutor
WHERE course_participation_id = ANY($1::uuid[]);

-- name: GetMatchingDraftByCourseParticipationIDs :many
-- Without changed_by: it names the lecturer, which is not the student's data
SELECT course_phase_id, course_participation_id, team_id, waitlist_position, waitlist_manual, locked,
       change_source, updated_at
FROM matching_draft
WHERE course_participation_id = ANY ($1::uuid[]);

-- name: GetMatchingExclusionByCourseParticipationIDs :many
SELECT *
FROM matching_exclusion
WHERE course_participation_id = ANY ($1::uuid[]);

-- name: GetWaitlistByCourseParticipationIDs :many
SELECT *
FROM waitlist
WHERE course_participation_id = ANY ($1::uuid[]);

-- name: GetPublishedPlacementByCourseParticipationIDs :many
SELECT *
FROM published_placement
WHERE course_participation_id = ANY ($1::uuid[]);

-- name: GetPublishMailByCourseParticipationIDs :many
SELECT *
FROM publish_mail
WHERE course_participation_id = ANY ($1::uuid[]);

-- name: DeleteMatchingDraftByCourseParticipationIDs :exec
DELETE FROM matching_draft
WHERE course_participation_id = ANY ($1::uuid[]);

-- name: DeleteMatchingExclusionByCourseParticipationIDs :exec
DELETE FROM matching_exclusion
WHERE course_participation_id = ANY ($1::uuid[]);

-- name: DeleteWaitlistByCourseParticipationIDs :exec
DELETE FROM waitlist
WHERE course_participation_id = ANY ($1::uuid[]);

-- name: DeletePublishedPlacementByCourseParticipationIDs :exec
DELETE FROM published_placement
WHERE course_participation_id = ANY ($1::uuid[]);

-- name: DeletePublishMailByCourseParticipationIDs :exec
DELETE FROM publish_mail
WHERE course_participation_id = ANY ($1::uuid[]);

-- name: GetTeaseWorkspaces :many
SELECT course_phase_id, allocations_draft, locked_students
FROM tease_workspace;

-- name: UpdateTeaseWorkspaceStudents :exec
UPDATE tease_workspace
SET allocations_draft = $2, locked_students = $3
WHERE course_phase_id = $1;
