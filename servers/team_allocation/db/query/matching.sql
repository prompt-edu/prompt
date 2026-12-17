-- name: GetMatchingConfig :one
SELECT *
FROM matching_config
WHERE course_phase_id = $1;

-- name: InsertDefaultMatchingConfig :exec
INSERT INTO matching_config (course_phase_id)
VALUES ($1)
ON CONFLICT (course_phase_id) DO NOTHING;

-- name: UpdateMatchingConfig :one
UPDATE matching_config
SET survey_enabled         = @survey_enabled,
    preference_mode        = @preference_mode,
    top_k                  = @top_k,
    skills_enabled         = @skills_enabled,
    preference_weight      = @preference_weight,
    constraint_weight      = @constraint_weight,
    waitlist_allowed       = @waitlist_allowed,
    seat_priority          = @seat_priority,
    show_waitlist_position = @show_waitlist_position,
    level_source           = @level_source,
    card_attributes        = @card_attributes,
    time_limit_seconds     = @time_limit_seconds,
    publish_mail_subject   = @publish_mail_subject,
    publish_mail_content   = @publish_mail_content,
    change_mail_subject    = @change_mail_subject,
    change_mail_content    = @change_mail_content,
    updated_at             = CURRENT_TIMESTAMP
WHERE course_phase_id = @course_phase_id
RETURNING *;

-- name: CopyMatchingConfig :exec
-- The target keeps (or gets) its own lot seed, so a copied phase does not repeat the source's lot.
-- card_attributes come from the caller, which points skill keys at the copied skills.
INSERT INTO matching_config (course_phase_id, survey_enabled, preference_mode, top_k, skills_enabled,
                             preference_weight, constraint_weight, waitlist_allowed, seat_priority,
                             show_waitlist_position, level_source, card_attributes, time_limit_seconds,
                             publish_mail_subject, publish_mail_content, change_mail_subject,
                             change_mail_content)
SELECT @target_course_phase_id::uuid, survey_enabled, preference_mode, top_k, skills_enabled,
       preference_weight, constraint_weight, waitlist_allowed, seat_priority, show_waitlist_position,
       level_source, @card_attributes::text[], time_limit_seconds, publish_mail_subject, publish_mail_content,
       change_mail_subject, change_mail_content
FROM matching_config
WHERE course_phase_id = @source_course_phase_id::uuid
ON CONFLICT (course_phase_id) DO UPDATE
    SET survey_enabled         = EXCLUDED.survey_enabled,
        preference_mode        = EXCLUDED.preference_mode,
        top_k                  = EXCLUDED.top_k,
        skills_enabled         = EXCLUDED.skills_enabled,
        preference_weight      = EXCLUDED.preference_weight,
        constraint_weight      = EXCLUDED.constraint_weight,
        waitlist_allowed       = EXCLUDED.waitlist_allowed,
        seat_priority          = EXCLUDED.seat_priority,
        show_waitlist_position = EXCLUDED.show_waitlist_position,
        level_source           = EXCLUDED.level_source,
        card_attributes        = EXCLUDED.card_attributes,
        time_limit_seconds     = EXCLUDED.time_limit_seconds,
        publish_mail_subject   = EXCLUDED.publish_mail_subject,
        publish_mail_content   = EXCLUDED.publish_mail_content,
        change_mail_subject    = EXCLUDED.change_mail_subject,
        change_mail_content    = EXCLUDED.change_mail_content,
        updated_at             = CURRENT_TIMESTAMP;

-- name: EnsureMatchingWorkspace :exec
INSERT INTO matching_workspace (course_phase_id)
VALUES ($1)
ON CONFLICT (course_phase_id) DO NOTHING;

-- name: GetMatchingWorkspace :one
SELECT *
FROM matching_workspace
WHERE course_phase_id = $1;

-- name: LockMatchingWorkspace :one
-- Serializes every writer of a phase's draft, saved and published state.
SELECT *
FROM matching_workspace
WHERE course_phase_id = $1
FOR UPDATE;

-- name: BumpMatchingWorkspaceVersion :one
UPDATE matching_workspace
SET version = version + 1
WHERE course_phase_id = $1
RETURNING version;

-- name: MarkMatchingWorkspaceSaved :one
UPDATE matching_workspace
SET saved_version = version,
    last_saved_at = CURRENT_TIMESTAMP
WHERE course_phase_id = $1
RETURNING *;

-- name: MarkMatchingWorkspacePublished :one
UPDATE matching_workspace
SET published         = TRUE,
    last_published_at = CURRENT_TIMESTAMP
WHERE course_phase_id = $1
RETURNING *;

-- name: SetMatchingWorkspaceLastRunAt :exec
INSERT INTO matching_workspace (course_phase_id, last_run_at)
VALUES (@course_phase_id, @last_run_at)
ON CONFLICT (course_phase_id) DO UPDATE SET last_run_at = EXCLUDED.last_run_at;

-- name: TouchMatchingConstraintsChanged :exec
INSERT INTO matching_workspace (course_phase_id, constraints_changed_at)
VALUES ($1, CURRENT_TIMESTAMP)
ON CONFLICT (course_phase_id) DO UPDATE SET constraints_changed_at = CURRENT_TIMESTAMP;

-- name: GetMatchingDraft :many
SELECT *
FROM matching_draft
WHERE course_phase_id = $1
ORDER BY course_participation_id;

-- name: GetMatchingDraftRows :many
SELECT *
FROM matching_draft
WHERE course_phase_id = @course_phase_id
  AND course_participation_id = ANY (@course_participation_ids::uuid[]);

-- name: UpsertMatchingDraft :one
INSERT INTO matching_draft (course_phase_id, course_participation_id, team_id, waitlist_position,
                            waitlist_manual, locked, changed_version, change_source, changed_by, updated_at)
VALUES (@course_phase_id, @course_participation_id, @team_id, @waitlist_position, @waitlist_manual,
        @locked, @changed_version, @change_source, @changed_by, CURRENT_TIMESTAMP)
ON CONFLICT (course_phase_id, course_participation_id) DO UPDATE
    SET team_id           = EXCLUDED.team_id,
        waitlist_position = EXCLUDED.waitlist_position,
        waitlist_manual   = EXCLUDED.waitlist_manual,
        locked            = EXCLUDED.locked,
        changed_version   = EXCLUDED.changed_version,
        change_source     = EXCLUDED.change_source,
        changed_by        = EXCLUDED.changed_by,
        updated_at        = CURRENT_TIMESTAMP
RETURNING *;

-- name: UnlockMatchingDraftForTeam :exec
-- A team about to be deleted takes its members' locks with it: a lock only exists inside a team.
UPDATE matching_draft
SET locked = FALSE
WHERE course_phase_id = @course_phase_id
  AND team_id = @team_id;

-- name: GetMatchingExclusions :many
SELECT *
FROM matching_exclusion
WHERE course_phase_id = $1
ORDER BY course_participation_id, team_id;

-- name: GetMatchingExclusionsForStudents :many
SELECT *
FROM matching_exclusion
WHERE course_phase_id = @course_phase_id
  AND course_participation_id = ANY (@course_participation_ids::uuid[])
ORDER BY course_participation_id, team_id;

-- name: InsertMatchingExclusion :exec
INSERT INTO matching_exclusion (course_phase_id, course_participation_id, team_id)
VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: DeleteMatchingExclusion :exec
DELETE
FROM matching_exclusion
WHERE course_phase_id = $1
  AND course_participation_id = $2
  AND team_id = $3;

-- name: ListMatchingConstraints :many
SELECT *
FROM matching_constraint
WHERE course_phase_id = $1
ORDER BY created_at, id;

-- name: GetMatchingConstraint :one
SELECT *
FROM matching_constraint
WHERE id = $1
  AND course_phase_id = $2;

-- name: CreateMatchingConstraint :one
-- Callers that leave attribute_values or source out get no values and 'manual'.
INSERT INTO matching_constraint (id, course_phase_id, team_ids, attribute_key, operator, attribute_value,
                                 attribute_values, min_count, max_count, every, hard, weight, origin,
                                 source, active)
VALUES (@id, @course_phase_id, @team_ids, @attribute_key, @operator, @attribute_value,
        COALESCE(@attribute_values::text[], '{}'), @min_count, @max_count, @every, @hard, @weight, @origin,
        COALESCE(NULLIF(@source::text, ''), 'manual'), @active)
RETURNING *;

-- name: UpdateMatchingConstraint :one
UPDATE matching_constraint
SET team_ids         = @team_ids,
    attribute_key    = @attribute_key,
    operator         = @operator,
    attribute_value  = @attribute_value,
    attribute_values = COALESCE(@attribute_values::text[], '{}'),
    min_count        = @min_count,
    max_count        = @max_count,
    every            = @every,
    hard             = @hard,
    weight           = @weight,
    active           = @active
WHERE id = @id
  AND course_phase_id = @course_phase_id
RETURNING *;

-- name: ListConstraintsUsingValueList :many
SELECT *
FROM matching_constraint
WHERE course_phase_id = @course_phase_id
  AND operator = 'inList'
  AND attribute_value = @value_list_id::text
ORDER BY created_at, id;

-- name: RewriteMatchingAttributeKeys :exec
-- Points constraints and card attributes that name an application question by its access key at
-- the question's id. One statement, so both change together. old_keys and new_keys are pairs.
WITH rewritten AS (
    UPDATE matching_constraint
    SET attribute_key = (@new_keys::text[])[array_position(@old_keys::text[], attribute_key)]
    WHERE matching_constraint.course_phase_id = @course_phase_id
      AND attribute_key = ANY (@old_keys::text[])
)
UPDATE matching_config
SET card_attributes = ARRAY(
        SELECT COALESCE((@new_keys::text[])[array_position(@old_keys::text[], card.key)], card.key)
        FROM unnest(matching_config.card_attributes) WITH ORDINALITY AS card(key, position)
        ORDER BY card.position)
WHERE matching_config.course_phase_id = @course_phase_id
  AND card_attributes && @old_keys::text[];

-- name: ListMatchingValueLists :many
SELECT *
FROM matching_value_list
WHERE course_phase_id = $1
ORDER BY lower(name), id;

-- name: GetMatchingValueList :one
SELECT *
FROM matching_value_list
WHERE id = $1
  AND course_phase_id = $2;

-- name: CreateMatchingValueList :one
INSERT INTO matching_value_list (id, course_phase_id, name, attribute_key, values)
VALUES (@id, @course_phase_id, @name, @attribute_key, @values)
RETURNING *;

-- name: UpdateMatchingValueList :one
UPDATE matching_value_list
SET name          = @name,
    attribute_key = @attribute_key,
    values        = @values
WHERE id = @id
  AND course_phase_id = @course_phase_id
RETURNING *;

-- name: DeleteMatchingValueList :execrows
DELETE
FROM matching_value_list
WHERE id = $1
  AND course_phase_id = $2;

-- name: CopyMatchingValueLists :exec
INSERT INTO matching_value_list (id, course_phase_id, name, attribute_key, values, created_at)
SELECT gen_random_uuid(), @target_course_phase_id::uuid, name, attribute_key, values, created_at
FROM matching_value_list
WHERE course_phase_id = @source_course_phase_id::uuid;

-- name: DeleteMatchingConstraint :execrows
DELETE
FROM matching_constraint
WHERE id = $1
  AND course_phase_id = $2;

-- name: DeleteImportedTeamConstraints :execrows
-- A new import replaces what an earlier one set for the project, constraints added by hand stay.
DELETE
FROM matching_constraint
WHERE course_phase_id = @course_phase_id
  AND origin = 'project'
  AND source = 'import'
  AND team_ids = ARRAY [@team_id::uuid];

-- name: DeleteConstraintsOnlyForTeam :exec
-- Removing the last team from a constraint would turn it into one for every team, so it goes.
DELETE
FROM matching_constraint
WHERE course_phase_id = @course_phase_id
  AND team_ids = ARRAY [@team_id::uuid];

-- name: RemoveTeamFromConstraints :exec
UPDATE matching_constraint
SET team_ids = array_remove(team_ids, @team_id::uuid)
WHERE course_phase_id = @course_phase_id
  AND @team_id::uuid = ANY (team_ids);

-- name: GetWaitlist :many
SELECT *
FROM waitlist
WHERE course_phase_id = $1
ORDER BY position, course_participation_id;

-- name: DeleteWaitlistByPhase :exec
DELETE
FROM waitlist
WHERE course_phase_id = $1;

-- name: InsertWaitlistEntry :exec
INSERT INTO waitlist (course_phase_id, course_participation_id, position, manually_moved)
VALUES ($1, $2, $3, $4);

-- name: GetPublishedPlacements :many
SELECT *
FROM published_placement
WHERE course_phase_id = $1
ORDER BY course_participation_id;

-- name: GetPublishedPlacement :one
SELECT *
FROM published_placement
WHERE course_phase_id = $1
  AND course_participation_id = $2;

-- name: DeletePublishedPlacementsByPhase :exec
DELETE
FROM published_placement
WHERE course_phase_id = $1;

-- name: InsertPublishedPlacement :exec
INSERT INTO published_placement (course_phase_id, course_participation_id, team_id, waitlist_position,
                                 student_first_name, student_last_name, published_at)
VALUES (@course_phase_id, @course_participation_id, @team_id, @waitlist_position, @student_first_name,
        @student_last_name, CURRENT_TIMESTAMP);

-- name: GetPublishedTeamMembers :many
SELECT course_participation_id, student_first_name, student_last_name
FROM published_placement
WHERE course_phase_id = @course_phase_id
  AND team_id = @team_id
ORDER BY student_first_name, student_last_name;

-- name: CountPublishedWaitlist :one
SELECT COUNT(*)::int
FROM published_placement
WHERE course_phase_id = $1
  AND waitlist_position IS NOT NULL;

-- name: GetLastPublishMails :many
-- The placement each student was last told about by a mail that was not released.
SELECT DISTINCT ON (course_participation_id) course_participation_id, placement
FROM publish_mail
WHERE course_phase_id = $1
ORDER BY course_participation_id, claimed_at DESC;

-- name: ClaimPublishMail :exec
INSERT INTO publish_mail (course_phase_id, course_participation_id, publish_id, placement)
SELECT @course_phase_id::uuid, unnest(@course_participation_ids::uuid[]), @publish_id::uuid, unnest(@placements::text[])
ON CONFLICT DO NOTHING;

-- name: ReleasePublishMailClaims :exec
DELETE
FROM publish_mail
WHERE course_phase_id = @course_phase_id
  AND publish_id = @publish_id
  AND course_participation_id = ANY (@course_participation_ids::uuid[]);

-- name: GetTeamPreferencesByCoursePhase :many
SELECT r.course_participation_id, r.team_id, r.preference
FROM student_team_preference_response r
JOIN team t ON t.id = r.team_id
WHERE t.course_phase_id = $1
ORDER BY r.course_participation_id, r.preference;

-- name: GetSkillResponsesByCoursePhase :many
SELECT r.course_participation_id, r.skill_id, r.skill_level
FROM student_skill_response r
JOIN skill s ON s.id = r.skill_id
WHERE s.course_phase_id = $1;
