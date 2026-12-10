BEGIN;

-- What a project is about. Students read it when they rank the projects.
ALTER TABLE team ADD COLUMN description TEXT NOT NULL DEFAULT '';

COMMIT;
