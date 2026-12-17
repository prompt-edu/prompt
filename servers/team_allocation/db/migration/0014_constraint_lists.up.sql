BEGIN;

-- Constraints for every attribute: "one of" a list of values ('in'), a country list of the phase
-- ('inList', attribute_value holds the list id), and "every member must match" (every, without
-- min or max). source tells constraints from a CSV import apart from those added by hand.
ALTER TABLE matching_constraint
    ADD COLUMN attribute_values TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN every BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN source TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'import')),
    DROP CONSTRAINT matching_constraint_operator_check,
    ADD CONSTRAINT matching_constraint_operator_check CHECK (operator IN ('eq', 'neq', 'gte', 'lte', 'in', 'inList')),
    DROP CONSTRAINT matching_constraint_bounds,
    ADD CONSTRAINT matching_constraint_bounds CHECK (
        (every AND min_count IS NULL AND max_count IS NULL)
        OR (NOT every
            AND (min_count IS NOT NULL OR max_count IS NOT NULL)
            AND (min_count IS NULL OR max_count IS NULL OR min_count <= max_count))
    );

-- Named value lists of a phase, like countries no member of a project may come from. Constraints
-- refer to a list, so a change of the list applies to every project that uses it.
CREATE TABLE matching_value_list (
    id              uuid PRIMARY KEY,
    course_phase_id uuid        NOT NULL,
    name            TEXT        NOT NULL,
    attribute_key   TEXT        NOT NULL DEFAULT 'nationality',
    values          TEXT[]      NOT NULL DEFAULT '{}',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX idx_matching_value_list_name ON matching_value_list (course_phase_id, lower(name));

COMMIT;
