-- name: GetAIProviderKeyStatus :one
-- Everything about the stored key except the key itself, which only the AI wiring reads.
SELECT course_phase_id, key_suffix, set_by, set_at
FROM ai_provider_key
WHERE course_phase_id = $1;

-- name: AIProviderKeyExists :one
SELECT EXISTS (SELECT 1
               FROM ai_provider_key
               WHERE course_phase_id = $1);

-- name: UpsertAIProviderKey :one
INSERT INTO ai_provider_key (course_phase_id, encrypted_key, key_suffix, set_by, set_at)
VALUES ($1, $2, $3, $4, CURRENT_TIMESTAMP)
ON CONFLICT (course_phase_id) DO UPDATE SET encrypted_key = EXCLUDED.encrypted_key,
                                            key_suffix    = EXCLUDED.key_suffix,
                                            set_by        = EXCLUDED.set_by,
                                            set_at        = EXCLUDED.set_at
RETURNING course_phase_id, key_suffix, set_by, set_at;

-- name: DeleteAIProviderKey :exec
DELETE
FROM ai_provider_key
WHERE course_phase_id = $1;

-- name: GetSealedAIProviderKey :one
-- The sealed key, for the AI calls of the phase. Only aiGateway opens it.
SELECT encrypted_key
FROM ai_provider_key
WHERE course_phase_id = $1;
