BEGIN;

-- allocations and tease_workspace were never changed by the up migration, so nothing is lost here
-- that existed before it.
DROP TABLE IF EXISTS publish_mail;
DROP TABLE IF EXISTS published_placement;
DROP TABLE IF EXISTS waitlist;
DROP TABLE IF EXISTS matching_workspace;
DROP TABLE IF EXISTS matching_exclusion;
DROP TABLE IF EXISTS matching_draft;
DROP TABLE IF EXISTS matching_constraint;
DROP TABLE IF EXISTS matching_config;

ALTER TABLE team
    DROP CONSTRAINT IF EXISTS team_size_valid,
    DROP COLUMN IF EXISTS min_size,
    DROP COLUMN IF EXISTS max_size;

COMMIT;
