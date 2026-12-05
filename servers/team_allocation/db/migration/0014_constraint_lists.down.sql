BEGIN;

DROP TABLE IF EXISTS matching_value_list;

-- The old schema cannot hold "one of", list and "every member" constraints, so they go.
DELETE FROM matching_constraint WHERE operator IN ('in', 'inList') OR every;

ALTER TABLE matching_constraint
    DROP CONSTRAINT matching_constraint_bounds,
    ADD CONSTRAINT matching_constraint_bounds CHECK (
        (min_count IS NOT NULL OR max_count IS NOT NULL)
        AND (min_count IS NULL OR max_count IS NULL OR min_count <= max_count)
    ),
    DROP CONSTRAINT matching_constraint_operator_check,
    ADD CONSTRAINT matching_constraint_operator_check CHECK (operator IN ('eq', 'neq', 'gte', 'lte')),
    DROP COLUMN IF EXISTS source,
    DROP COLUMN IF EXISTS every,
    DROP COLUMN IF EXISTS attribute_values;

COMMIT;
