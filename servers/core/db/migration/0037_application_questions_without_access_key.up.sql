-- Later phases reference an exported application question by its id, so the free-text access
-- key goes away (#2348). A question is exported when "Accessible for Other Phases" is on. File
-- upload answers were never exported, so file upload questions lose the toggle.
BEGIN;

ALTER TABLE application_question_text
    DROP COLUMN access_key;

ALTER TABLE application_question_multi_select
    DROP COLUMN access_key;

ALTER TABLE application_question_file_upload
    DROP COLUMN access_key,
    DROP COLUMN accessible_for_other_phases;

-- The Application phase provides the answers without the key.
UPDATE course_phase_type_participation_provided_output_dto po
SET specification = '
    {
      "type": "array",
      "items": {
        "oneOf": [
          {
            "type": "object",
            "properties": {
              "questionID": {
                "type": "string",
                "format": "uuid"
              },
              "title": {
                "type": "string"
              },
              "answer": {
                "type": "string"
              },
              "order_num": {
                "type": "integer"
              },
              "type": {
                "type": "string",
                "enum": [
                  "text"
                ]
              }
            },
            "required": [
              "questionID",
              "title",
              "answer",
              "order_num",
              "type"
            ]
          },
          {
            "type": "object",
            "properties": {
              "questionID": {
                "type": "string",
                "format": "uuid"
              },
              "title": {
                "type": "string"
              },
              "answer": {
                "type": "array",
                "items": {
                  "type": "string"
                }
              },
              "order_num": {
                "type": "integer"
              },
              "type": {
                "type": "string",
                "enum": [
                  "multiselect"
                ]
              }
            },
            "required": [
              "questionID",
              "title",
              "answer",
              "order_num",
              "type"
            ]
          }
        ]
      }
    }
'::jsonb
FROM course_phase_type cpt
WHERE cpt.id = po.course_phase_type_id
  AND cpt.name = 'Application'
  AND po.dto_name = 'applicationAnswers'
  AND po.endpoint_path = 'core';

-- Phases that read the answers (Interview, Team Allocation) require the question id and title
-- instead of the key, so the course configurator keeps matching them with the Application phase.
UPDATE course_phase_type_participation_required_input_dto
SET specification = '
    {
      "type": "array",
      "items": {
        "oneOf": [
          {
            "type": "object",
            "properties": {
              "questionID": {
                "type": "string",
                "format": "uuid"
              },
              "title": {
                "type": "string"
              },
              "answer": {
                "type": "string"
              },
              "order_num": {
                "type": "integer"
              },
              "type": {
                "type": "string",
                "enum": [
                  "text"
                ]
              }
            },
            "required": [
              "questionID",
              "title",
              "answer",
              "order_num",
              "type"
            ]
          },
          {
            "type": "object",
            "properties": {
              "questionID": {
                "type": "string",
                "format": "uuid"
              },
              "title": {
                "type": "string"
              },
              "answer": {
                "type": "array",
                "items": {
                  "type": "string"
                }
              },
              "order_num": {
                "type": "integer"
              },
              "type": {
                "type": "string",
                "enum": [
                  "multiselect"
                ]
              }
            },
            "required": [
              "questionID",
              "title",
              "answer",
              "order_num",
              "type"
            ]
          }
        ]
      }
    }
'::jsonb
WHERE dto_name = 'applicationAnswers';

COMMIT;
