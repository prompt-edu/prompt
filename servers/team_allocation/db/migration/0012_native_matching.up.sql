BEGIN;

-- Native matching replaces TEASE. Everything a course phase has today stays: published allocations
-- become the saved and published state, and the matching draft starts from them. Phases that only
-- have an unsaved TEASE draft keep that draft as the starting point. tease_workspace itself is kept
-- untouched and is dropped in a later release.

-- A size set on a team is a hard bound. Without one, constraints in the matching decide.
ALTER TABLE team
    ADD COLUMN min_size INT,
    ADD COLUMN max_size INT,
    ADD CONSTRAINT team_size_valid CHECK (
        (min_size IS NULL OR min_size >= 0)
        AND (max_size IS NULL OR max_size >= 1)
        AND (min_size IS NULL OR max_size IS NULL OR min_size <= max_size)
    );

-- Missing rows mean the defaults below, which match how the phase behaved before.
CREATE TABLE matching_config (
    course_phase_id        uuid PRIMARY KEY,
    survey_enabled         BOOLEAN NOT NULL DEFAULT TRUE,
    preference_mode        TEXT    NOT NULL DEFAULT 'all' CHECK (preference_mode IN ('none', 'top_k', 'all')),
    top_k                  INT     NOT NULL DEFAULT 3 CHECK (top_k >= 1),
    skills_enabled         BOOLEAN NOT NULL DEFAULT TRUE,
    preference_weight      INT     NOT NULL DEFAULT 60 CHECK (preference_weight BETWEEN 0 AND 100),
    constraint_weight      INT     NOT NULL DEFAULT 60 CHECK (constraint_weight BETWEEN 0 AND 100),
    waitlist_allowed       BOOLEAN NOT NULL DEFAULT FALSE,
    seat_priority          TEXT    NOT NULL DEFAULT 'level' CHECK (seat_priority IN ('level', 'lot')),
    lot_seed               BIGINT  NOT NULL DEFAULT (floor(random() * 2147483647))::BIGINT,
    show_waitlist_position BOOLEAN NOT NULL DEFAULT TRUE,
    level_source           TEXT    NOT NULL DEFAULT 'assessment' CHECK (level_source IN ('assessment', 'application', 'none')),
    card_attributes        TEXT[]  NOT NULL DEFAULT ARRAY['studyProgram', 'semester'],
    time_limit_seconds     INT     NOT NULL DEFAULT 20 CHECK (time_limit_seconds BETWEEN 1 AND 300),
    publish_mail_subject   TEXT    NOT NULL DEFAULT 'The teams for {{coursePhaseName}} are ready',
    publish_mail_content   TEXT    NOT NULL DEFAULT '<p>Hi {{firstName}},</p><p>The teams for {{coursePhaseName}} in {{courseName}} are ready. {{placement}}</p><p>You can find all details in PROMPT: {{coursePhaseLink}}</p><p>If you have any questions, simply reply to this mail.</p><p>Best regards,<br>The {{courseName}} team</p>',
    change_mail_subject    TEXT    NOT NULL DEFAULT 'An update on the teams for {{coursePhaseName}}',
    change_mail_content    TEXT    NOT NULL DEFAULT '<p>Hi {{firstName}},</p><p>There is an update on the teams for {{coursePhaseName}} in {{courseName}}. {{placement}}</p><p>You can find all details in PROMPT: {{coursePhaseLink}}</p><p>If you have any questions, simply reply to this mail.</p><p>Best regards,<br>The {{courseName}} team</p>',
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Team sizes and needs. origin 'project' is set with the project and is fixed in the matching,
-- origin 'matching' is added while matching. An empty team_ids list applies to every team.
CREATE TABLE matching_constraint (
    id              uuid PRIMARY KEY,
    course_phase_id uuid    NOT NULL,
    team_ids        uuid[]  NOT NULL DEFAULT '{}',
    attribute_key   TEXT    NOT NULL,
    operator        TEXT    NOT NULL DEFAULT 'eq' CHECK (operator IN ('eq', 'neq', 'gte', 'lte')),
    attribute_value TEXT    NOT NULL DEFAULT '',
    min_count       INT CHECK (min_count IS NULL OR min_count >= 0),
    max_count       INT CHECK (max_count IS NULL OR max_count >= 0),
    hard            BOOLEAN NOT NULL DEFAULT TRUE,
    weight          INT     NOT NULL DEFAULT 10 CHECK (weight BETWEEN 1 AND 100),
    origin          TEXT    NOT NULL CHECK (origin IN ('project', 'matching')),
    active          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT matching_constraint_bounds CHECK (
        (min_count IS NOT NULL OR max_count IS NOT NULL)
        AND (min_count IS NULL OR max_count IS NULL OR min_count <= max_count)
    )
);
CREATE INDEX idx_matching_constraint_phase ON matching_constraint (course_phase_id);

-- Live draft, one row per student that was placed, waitlisted or locked at least once.
CREATE TABLE matching_draft (
    course_phase_id         uuid    NOT NULL,
    course_participation_id uuid    NOT NULL,
    team_id                 uuid REFERENCES team (id) ON DELETE SET NULL,
    waitlist_position       INT,
    waitlist_manual         BOOLEAN NOT NULL DEFAULT FALSE,
    locked                  BOOLEAN NOT NULL DEFAULT FALSE,
    -- Workspace version of the last change to this row, so a run can tell manual changes apart.
    changed_version         BIGINT  NOT NULL DEFAULT 0,
    -- Who made the last change, shown on the student's card: a lecturer by hand, a run, or this migration.
    change_source           TEXT CHECK (change_source IN ('manual', 'run', 'migration')),
    changed_by              TEXT,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (course_phase_id, course_participation_id),
    CONSTRAINT matching_draft_one_place CHECK (team_id IS NULL OR waitlist_position IS NULL)
);

CREATE TABLE matching_exclusion (
    course_phase_id         uuid NOT NULL,
    course_participation_id uuid NOT NULL,
    team_id                 uuid NOT NULL REFERENCES team (id) ON DELETE CASCADE,
    PRIMARY KEY (course_phase_id, course_participation_id, team_id)
);

CREATE TABLE matching_workspace (
    course_phase_id   uuid PRIMARY KEY,
    version                BIGINT  NOT NULL DEFAULT 0,
    saved_version          BIGINT,
    last_saved_at          TIMESTAMPTZ,
    published              BOOLEAN NOT NULL DEFAULT FALSE,
    last_published_at      TIMESTAMPTZ,
    last_run_at            TIMESTAMPTZ,
    constraints_changed_at TIMESTAMPTZ
);

-- Saved waitlist, written together with allocations on Save.
CREATE TABLE waitlist (
    course_phase_id         uuid    NOT NULL,
    course_participation_id uuid    NOT NULL,
    position                INT     NOT NULL,
    manually_moved          BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (course_phase_id, course_participation_id)
);

-- What students saw at the last Publish. Student endpoints read only this table, so it keeps the
-- names students see for their team mates even after the saved state moves on.
CREATE TABLE published_placement (
    course_phase_id         uuid NOT NULL,
    course_participation_id uuid NOT NULL,
    team_id                 uuid REFERENCES team (id) ON DELETE SET NULL,
    waitlist_position       INT,
    student_first_name      TEXT NOT NULL DEFAULT '',
    student_last_name       TEXT NOT NULL DEFAULT '',
    published_at            TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (course_phase_id, course_participation_id)
);

-- Claims against sending the same publish mail twice. placement is what the mail told the student:
-- a team id, 'waitlist' or 'none'. A publish mails everyone whose placement differs from their last
-- claim, so releasing the claim of a failed mail makes the next publish send it again.
CREATE TABLE publish_mail (
    course_phase_id         uuid NOT NULL,
    course_participation_id uuid NOT NULL,
    publish_id              uuid NOT NULL,
    placement               TEXT NOT NULL,
    claimed_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (course_phase_id, course_participation_id, publish_id)
);

-- Existing allocations: the draft starts from them, they count as saved and published.
INSERT INTO matching_draft (course_phase_id, course_participation_id, team_id, change_source)
SELECT a.course_phase_id, a.course_participation_id, a.team_id, 'migration'
FROM allocations a;

INSERT INTO published_placement (course_phase_id, course_participation_id, team_id, student_first_name, student_last_name, published_at)
SELECT a.course_phase_id, a.course_participation_id, a.team_id, a.student_first_name, a.student_last_name, a.updated_at::timestamptz
FROM allocations a;

-- Students saw these allocations before, so they count as told and only a change mails them.
INSERT INTO publish_mail (course_phase_id, course_participation_id, publish_id, placement, claimed_at)
SELECT a.course_phase_id, a.course_participation_id, md5(a.course_phase_id::text || ':migration')::uuid, a.team_id::text,
       a.updated_at::timestamptz
FROM allocations a;

INSERT INTO matching_workspace (course_phase_id, version, saved_version, last_saved_at, published, last_published_at)
SELECT a.course_phase_id, 1, 1, MAX(a.updated_at)::timestamptz, TRUE, MAX(a.updated_at)::timestamptz
FROM allocations a
GROUP BY a.course_phase_id;

-- A TEASE draft wins over the allocations when it is newer than the last save, or when the phase has
-- no allocations at all. Saved and published state stays with the allocations in both cases. The JSON
-- is checked piece by piece and compared as text, so a malformed draft is skipped instead of failing
-- the migration, and a draft without a single usable entry leaves the draft from the allocations.
CREATE TEMP TABLE tease_draft_row ON COMMIT DROP AS
SELECT DISTINCT ON (tw.course_phase_id, (student.value #>> '{}')::uuid)
       tw.course_phase_id,
       (student.value #>> '{}')::uuid AS course_participation_id,
       t.id AS team_id
FROM tease_workspace tw
LEFT JOIN (
    SELECT course_phase_id, MAX(updated_at)::timestamptz AS last_allocated_at
    FROM allocations
    GROUP BY course_phase_id
) a ON a.course_phase_id = tw.course_phase_id
CROSS JOIN LATERAL jsonb_array_elements(
    CASE WHEN jsonb_typeof(tw.allocations_draft) = 'array' THEN tw.allocations_draft ELSE '[]'::jsonb END
) AS alloc(value)
CROSS JOIN LATERAL jsonb_array_elements(
    CASE WHEN jsonb_typeof(alloc.value) = 'object' AND jsonb_typeof(alloc.value -> 'students') = 'array'
         THEN alloc.value -> 'students' ELSE '[]'::jsonb END
) AS student(value)
JOIN team t ON t.id::text = alloc.value ->> 'projectId' AND t.course_phase_id = tw.course_phase_id
WHERE (
      a.last_allocated_at IS NULL
      OR tw.last_saved_at > GREATEST(a.last_allocated_at, COALESCE(tw.last_exported_at, '-infinity'::timestamptz))
  )
  AND jsonb_typeof(student.value) = 'string'
  AND (student.value #>> '{}') ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
ORDER BY tw.course_phase_id, (student.value #>> '{}')::uuid, t.id;

CREATE TEMP TABLE tease_draft_phase ON COMMIT DROP AS
SELECT DISTINCT course_phase_id FROM tease_draft_row;

DELETE FROM matching_draft d
USING tease_draft_phase p
WHERE d.course_phase_id = p.course_phase_id;

INSERT INTO matching_draft (course_phase_id, course_participation_id, team_id, change_source)
SELECT course_phase_id, course_participation_id, team_id, 'migration'
FROM tease_draft_row;

-- Phases with allocations now hold a draft that differs from the saved state.
UPDATE matching_workspace w
SET version = 2
FROM tease_draft_phase p
WHERE w.course_phase_id = p.course_phase_id;

INSERT INTO matching_workspace (course_phase_id, version)
SELECT p.course_phase_id, 1
FROM tease_draft_phase p
WHERE NOT EXISTS (SELECT 1 FROM matching_workspace w WHERE w.course_phase_id = p.course_phase_id);

-- TEASE locks are [studentID, projectID] pairs. A lock only carries over where the draft has the
-- student in that team.
UPDATE matching_draft d
SET locked = TRUE
FROM tease_workspace tw
CROSS JOIN LATERAL jsonb_array_elements(
    CASE WHEN jsonb_typeof(tw.locked_students) = 'array' THEN tw.locked_students ELSE '[]'::jsonb END
) AS lock(value)
WHERE d.course_phase_id = tw.course_phase_id
  AND jsonb_typeof(lock.value) = 'array'
  AND lower(lock.value ->> 0) = d.course_participation_id::text
  AND lower(lock.value ->> 1) = d.team_id::text;

-- ON COMMIT DROP would remove them too, but sqlc reads this file and would keep them as models
DROP TABLE tease_draft_row, tease_draft_phase;

COMMIT;
