ALTER TABLE privacy_deletion_request
  ADD COLUMN subject_identifiers jsonb;

ALTER TABLE privacy_deletion_subrequest
  ADD COLUMN api_url text NOT NULL DEFAULT '',
  ADD COLUMN pending_file_ids uuid[] NOT NULL DEFAULT '{}';
