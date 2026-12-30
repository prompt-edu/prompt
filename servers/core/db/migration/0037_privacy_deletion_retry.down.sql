ALTER TABLE privacy_deletion_subrequest
  DROP COLUMN pending_file_ids,
  DROP COLUMN api_url;

ALTER TABLE privacy_deletion_request
  DROP COLUMN subject_identifiers;
