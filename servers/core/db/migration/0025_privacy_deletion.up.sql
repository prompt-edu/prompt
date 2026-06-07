-- Migration: Add Privacy Deletion Tables

CREATE TYPE privacy_deletion_request_state AS ENUM (
  'pending_approval',
  'rejected',
  'in_progress',
  'succeeded',
  'failed',
  'partially_failed'
);

CREATE TYPE privacy_deletion_subrequest_state AS ENUM (
  'pending',
  'in_progress',
  'succeeded',
  'failed'
);

CREATE TABLE privacy_deletion_request (
  id                    uuid                            PRIMARY KEY,
  user_id               uuid                            NOT NULL,
  student_id            uuid                            REFERENCES student(id) ON DELETE SET NULL,
  requested_at          timestamptz                     NOT NULL DEFAULT now(),
  state                 privacy_deletion_request_state  NOT NULL DEFAULT 'pending_approval',
  auditor_id            text                            NOT NULL DEFAULT '',
  auditor_name          text                            NOT NULL DEFAULT '',
  auditor_email         text                            NOT NULL DEFAULT '',
  auditor_responded_at  timestamptz,
  auditor_note          text                            NOT NULL DEFAULT '',
  completed_at          timestamptz
);

-- Enforce at most one non-terminal request per user.
CREATE UNIQUE INDEX privacy_deletion_request_one_open_per_user
  ON privacy_deletion_request (user_id)
  WHERE state IN ('pending_approval', 'in_progress');

CREATE TABLE privacy_deletion_subrequest (
  id                    uuid                              PRIMARY KEY,
  deletion_request_id   uuid                              NOT NULL REFERENCES privacy_deletion_request(id) ON DELETE CASCADE,
  source_name           text                              NOT NULL,
  state                 privacy_deletion_subrequest_state NOT NULL DEFAULT 'pending',
  created_at            timestamptz                       NOT NULL DEFAULT now(),
  completed_at          timestamptz,
  error_message         text                              NOT NULL DEFAULT ''
);

CREATE VIEW privacy_deletion_request_with_subrequests AS
SELECT
  r.id,
  r.user_id,
  r.student_id,
  r.requested_at,
  r.state,
  r.auditor_id,
  r.auditor_name,
  r.auditor_email,
  r.auditor_responded_at,
  r.auditor_note,
  r.completed_at,
  COALESCE(
    jsonb_agg(
      json_build_object(
        'id', sr.id,
        'source_name', sr.source_name,
        'state', sr.state,
        'created_at', sr.created_at,
        'completed_at', sr.completed_at,
        'error_message', sr.error_message
      ) ORDER BY sr.created_at ASC
    ) FILTER (WHERE sr.id IS NOT NULL),
    '[]'::jsonb
  ) AS subrequests
FROM privacy_deletion_request r
LEFT JOIN privacy_deletion_subrequest sr ON sr.deletion_request_id = r.id
GROUP BY r.id;
