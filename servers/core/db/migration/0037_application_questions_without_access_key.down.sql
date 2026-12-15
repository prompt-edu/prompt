BEGIN;

-- The keys are gone, so every exported question gets its id as key. That keeps the answers
-- flowing to later phases with the previous version, which only exports questions with a key.
ALTER TABLE application_question_text
    ADD COLUMN access_key VARCHAR(50) DEFAULT '';
UPDATE application_question_text
SET access_key = id::text
WHERE accessible_for_other_phases = true;

ALTER TABLE application_question_multi_select
    ADD COLUMN access_key VARCHAR(50) DEFAULT '';
UPDATE application_question_multi_select
SET access_key = id::text
WHERE accessible_for_other_phases = true;

ALTER TABLE application_question_file_upload
    ADD COLUMN accessible_for_other_phases BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN access_key                  TEXT;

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
              "key": {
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
              "key",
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
              "key": {
                "type": "string"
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
              "key",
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

UPDATE course_phase_type_participation_required_input_dto
SET specification = '
    {
      "type": "array",
      "items": {
        "oneOf": [
          {
            "type": "object",
            "properties": {
              "answer": {
                "type": "string"
              },
              "key": {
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
              "answer",
              "key",
              "order_num",
              "type"
            ]
          },
          {
            "type": "object",
            "properties": {
              "answer": {
                "type": "array",
                "items": {
                  "type": "string"
                }
              },
              "key": {
                "type": "string"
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
              "answer",
              "key",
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
