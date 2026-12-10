
-- name: GetAllDeletionRequests :many
SELECT
  v.*,
  s.first_name AS student_first_name,
  s.last_name  AS student_last_name,
  s.email      AS student_email,
  (r.subject_identifiers IS NOT NULL)::boolean AS retryable
FROM privacy_deletion_request_with_subrequests v
JOIN privacy_deletion_request r ON r.id = v.id
LEFT JOIN student s ON s.id = v.student_id
ORDER BY (v.status = 'pending_approval') DESC, v.requested_at DESC;

-- name: GetOpenDeletionRequestForUser :one
SELECT * FROM privacy_deletion_request
WHERE user_id = $1 AND status IN ('pending_approval', 'in_progress')
LIMIT 1;

-- name: GetLatestDeletionRequestForUserWithSubrequests :one
SELECT * FROM privacy_deletion_request_with_subrequests
WHERE user_id = $1
ORDER BY requested_at DESC
LIMIT 1;

-- name: GetDeletionRequestByID :one
SELECT * FROM privacy_deletion_request WHERE id = $1;

-- name: GetDeletionRequestByIDWithSubrequests :one
SELECT * FROM privacy_deletion_request_with_subrequests WHERE id = $1;

-- name: CreateNewDeletionRequest :one
INSERT INTO privacy_deletion_request (id, user_id, student_id, status, recipient_email)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: CreateAdminInitiatedDeletionRequest :one
INSERT INTO privacy_deletion_request (
  id, user_id, student_id, status,
  auditor_id, auditor_name, auditor_email, auditor_note, auditor_responded_at,
  recipient_email
)
VALUES ($1, NULL, $2, 'in_progress', $3, $4, $5, $6, now(), $7)
RETURNING *;

-- name: SetDeletionRequestAuditor :exec
UPDATE privacy_deletion_request
SET auditor_id           = $2,
    auditor_name         = $3,
    auditor_email        = $4,
    auditor_note         = $5,
    auditor_responded_at = now()
WHERE id = $1;

-- name: SetDeletionRequestStatus :one
-- A succeeded request needs no retry, so it drops the identifiers and file IDs kept for one.
WITH cleared_subrequests AS (
  UPDATE privacy_deletion_subrequest
  SET pending_file_ids = '{}'
  WHERE deletion_request_id = $1 AND $2::privacy_deletion_request_status = 'succeeded'
)
UPDATE privacy_deletion_request
SET status              = $2,
    completed_at        = CASE WHEN $2::privacy_deletion_request_status IN ('rejected', 'succeeded', 'failed') THEN now() ELSE completed_at END,
    subject_identifiers = CASE WHEN $2::privacy_deletion_request_status = 'succeeded' THEN NULL ELSE subject_identifiers END
WHERE privacy_deletion_request.id = $1
RETURNING *;

-- name: SetDeletionRequestSubjectIdentifiers :exec
UPDATE privacy_deletion_request
SET subject_identifiers = $2
WHERE id = $1;

-- name: RestartFailedDeletionRequest :one
UPDATE privacy_deletion_request
SET status       = 'in_progress',
    completed_at = NULL
WHERE id = $1 AND status = 'failed' AND subject_identifiers IS NOT NULL
RETURNING *;

-- name: SetDeletionRequestStatusIfPending :one
UPDATE privacy_deletion_request
SET status       = $2,
    completed_at = CASE WHEN $2::privacy_deletion_request_status IN ('rejected', 'succeeded', 'failed') THEN now() ELSE completed_at END
WHERE id = $1 AND status = 'pending_approval'
RETURNING *;

-- name: GetDeletionRequestsByIDsWithSubrequests :many
SELECT * FROM privacy_deletion_request_with_subrequests
WHERE id = ANY($1::uuid[]);

-- name: ScrubDeletionRequestAuditorByID :exec
UPDATE privacy_deletion_request
SET auditor_name  = '',
    auditor_email = ''
WHERE auditor_id = $1;

-- name: ClearDeletionRequestRecipientEmail :exec
UPDATE privacy_deletion_request
SET recipient_email = ''
WHERE id = $1;

-- name: CreateNewDeletionSubrequest :one
INSERT INTO privacy_deletion_subrequest (id, deletion_request_id, source_name, api_url, status)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: ResetFailedDeletionSubrequests :many
-- A failed request has no run in flight, so a pending subrequest of it is one whose
-- outcome was never recorded. It is retried together with the failed ones.
UPDATE privacy_deletion_subrequest
SET status        = 'pending',
    completed_at  = NULL,
    error_message = ''
WHERE deletion_request_id = $1 AND status IN ('failed', 'pending')
RETURNING *;

-- name: SetDeletionSubrequestStatus :one
-- pending_file_ids lists the files whose cleanup failed, so a retry deletes them even once
-- the subject's records no longer lead to them.
UPDATE privacy_deletion_subrequest
SET status           = $2,
    completed_at     = CASE WHEN $2::privacy_deletion_subrequest_status IN ('succeeded', 'failed') THEN now() ELSE completed_at END,
    error_message    = $3,
    pending_file_ids = COALESCE(sqlc.narg(pending_file_ids)::uuid[], '{}')
WHERE id = $1
RETURNING *;
