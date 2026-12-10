-- Team Allocation works without any of its participation inputs; add the optional application score.
UPDATE course_phase_type_participation_required_input_dto
SET optional = true
WHERE dto_name IN ('applicationAnswers', 'devices', 'scoreLevel')
  AND course_phase_type_id IN (SELECT id FROM course_phase_type WHERE name = 'Team Allocation');

INSERT INTO course_phase_type_participation_required_input_dto (id, course_phase_type_id, dto_name, specification, optional)
SELECT gen_random_uuid(), t.id, 'score', '{"type": "integer"}'::jsonb, true
FROM course_phase_type t
WHERE t.name = 'Team Allocation'
  AND NOT EXISTS (
    SELECT 1
    FROM course_phase_type_participation_required_input_dto d
    WHERE d.course_phase_type_id = t.id
      AND d.dto_name = 'score'
  );
