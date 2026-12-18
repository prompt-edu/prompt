-- name: DeleteInterviewSlotsByCoursePhase :exec
-- interview_assignment dropped by cascase
DELETE FROM interview_slot
WHERE
    course_phase_id = $1;

-- name: DeleteInterviewReviewsByCoursePhase :exec
DELETE FROM interview_review
WHERE
    course_phase_id = $1;
