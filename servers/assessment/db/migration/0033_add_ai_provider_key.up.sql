BEGIN;

-- The Logos key of a course phase, which the AI server needs on every call. The key is sealed
-- with AES-GCM (see aiProviderKey/encryption.go) and bound to its course phase, so a sealed key
-- moved to another phase does not open. Only its last four characters are kept in clear text,
-- for the settings page.
CREATE TABLE IF NOT EXISTS ai_provider_key
(
    course_phase_id uuid PRIMARY KEY,
    encrypted_key   bytea                    NOT NULL,
    key_suffix      text                     NOT NULL,
    set_by          text                     NOT NULL,
    set_at          timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

COMMIT;
