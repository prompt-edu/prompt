DELETE FROM course_phase_type_participation_required_input_dto
WHERE dto_name = 'score'
  AND course_phase_type_id IN (SELECT id FROM course_phase_type WHERE name = 'Team Allocation');

UPDATE course_phase_type_participation_required_input_dto
SET optional = false
WHERE dto_name IN ('applicationAnswers', 'devices', 'scoreLevel')
  AND course_phase_type_id IN (SELECT id FROM course_phase_type WHERE name = 'Team Allocation');
