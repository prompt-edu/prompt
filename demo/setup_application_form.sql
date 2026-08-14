-- =============================================================================
-- PROMPT 2.0 -- thesis live-demo: application form for "How to Be a CEO"
-- =============================================================================
-- ONE-TIME setup. Creates a varied CEO-themed application form so the
-- application panel has enough content to scroll nicely next to the
-- student-history / notes panels, with the question types interleaved
-- (text / checkbox multi-select / single-select / file upload).
--
-- Question mix (13):
--   8x text, 2x multi-select (checkbox), 2x single-select (checkmark),
--   1x file upload (bottom; left unanswered on purpose in the demo).
--
-- Idempotent + additive: deterministic UUIDs + ON CONFLICT DO NOTHING, and a
-- final pass that fixes the display order by access_key. Safe to re-run.
--
-- Target: How to Be a CEO / Application phase 3ae5c884-3c4d-4630-bbce-c3cc524df8fb
-- Run:  docker exec -i prompt-db psql -U prompt-postgres -d prompt < demo/setup_application_form.sql
-- =============================================================================

\set ceo_app_phase '3ae5c884-3c4d-4630-bbce-c3cc524df8fb'

BEGIN;

-- Text questions -------------------------------------------------------------
INSERT INTO application_question_text
  (id, course_phase_id, title, description, placeholder, validation_regex,
   error_message, is_required, allowed_length, order_num, accessible_for_other_phases, access_key)
VALUES
  (md5('ceo-q-motivation')::uuid, :'ceo_app_phase',
   'Why do you want to become a CEO?', 'Tell us what truly drives you to lead a company.',
   'My motivation to lead...', NULL, '', true, 500, 1, false, 'motivation'),
  (md5('ceo-q-philosophy')::uuid, :'ceo_app_phase',
   'Describe your leadership philosophy in a sentence or two.', 'What principles guide how you lead?',
   'I believe great leaders...', NULL, '', true, 300, 3, false, 'leadership_philosophy'),
  (md5('ceo-q-achievement')::uuid, :'ceo_app_phase',
   'What professional achievement are you most proud of?', 'Pick one accomplishment and tell us why it matters.',
   'The achievement I am most proud of...', NULL, '', true, 500, 5, false, 'greatest_achievement'),
  (md5('ceo-q-hardcall')::uuid, :'ceo_app_phase',
   'Describe a time you led a team through a hard decision.', 'What was at stake, what did you decide, and what happened?',
   'The situation was...', NULL, '', true, 500, 6, false, 'hard_decision'),
  (md5('ceo-q-failure')::uuid, :'ceo_app_phase',
   'Tell us about a significant failure and what you learned from it.', 'We value candor -- what went wrong and how did it change you?',
   'One failure that shaped me...', NULL, '', true, 500, 8, false, 'failure'),
  (md5('ceo-q-weakness')::uuid, :'ceo_app_phase',
   'What is your biggest weakness as a leader?', 'Be honest -- self-awareness matters more than perfection.',
   'My biggest weakness is...', NULL, '', true, 400, 10, false, 'weakness'),
  (md5('ceo-q-first90')::uuid, :'ceo_app_phase',
   'What would your first 90 days as CEO look like?', 'Describe your plan for the first three months at the helm.',
   'In my first 90 days I would...', NULL, '', true, 500, 11, false, 'first_90_days'),
  (md5('ceo-q-whyaccept')::uuid, :'ceo_app_phase',
   'Why should we admit you to this program?', 'What will you bring that the rest of the cohort will not?',
   'You should admit me because...', NULL, '', true, 500, 12, false, 'why_accept')
ON CONFLICT (id) DO NOTHING;

-- Multi-select questions: 2 checkbox (max 3) + 2 single-select (max 1) -------
INSERT INTO application_question_multi_select
  (id, course_phase_id, title, description, placeholder, error_message,
   is_required, min_select, max_select, options, order_num, accessible_for_other_phases, access_key)
VALUES
  (md5('ceo-q-strengths')::uuid, :'ceo_app_phase',
   'Which leadership areas are your strongest?', 'Pick up to three that best describe you.', '', '', true, 1, 3,
   ARRAY['Vision & Strategy','Fundraising','Product','Operations','Hiring & Culture','Public Speaking'],
   2, false, 'strengths'),
  (md5('ceo-q-stage')::uuid, :'ceo_app_phase',
   'Which kind of company do you most want to lead?', 'Choose one.', '', '', true, 1, 1,
   ARRAY['Pre-seed startup','Growth-stage scale-up','Public company','Non-profit'],
   4, false, 'company_stage'),
  (md5('ceo-q-industries')::uuid, :'ceo_app_phase',
   'Which industries excite you most?', 'Pick up to three.', '', '', true, 1, 3,
   ARRAY['Technology','Finance','Healthcare','Energy','Retail','Media & Entertainment','Space'],
   7, false, 'industries'),
  (md5('ceo-q-risk')::uuid, :'ceo_app_phase',
   'How would you describe your risk appetite?', 'Choose one.', '', '', true, 1, 1,
   ARRAY['Conservative','Balanced','Aggressive','All-in'],
   9, false, 'risk_appetite')
ON CONFLICT (id) DO NOTHING;

-- File upload question (bottom) ----------------------------------------------
INSERT INTO application_question_file_upload
  (id, course_phase_id, title, description, is_required, allowed_file_types, max_file_size_mb, order_num, accessible_for_other_phases, access_key)
VALUES
  (md5('ceo-q-cv')::uuid, :'ceo_app_phase',
   'Upload your CV or a one-page vision statement.',
   'PDF, max 10 MB.', false, 'application/pdf', 10, 13, false, 'cv')
ON CONFLICT (id) DO NOTHING;

-- Fix display order by access_key (robust if some questions already existed) --
UPDATE application_question_text SET order_num = CASE access_key
    WHEN 'motivation' THEN 1 WHEN 'leadership_philosophy' THEN 3
    WHEN 'greatest_achievement' THEN 5 WHEN 'hard_decision' THEN 6
    WHEN 'failure' THEN 8 WHEN 'weakness' THEN 10
    WHEN 'first_90_days' THEN 11 WHEN 'why_accept' THEN 12 END
WHERE course_phase_id = :'ceo_app_phase';

UPDATE application_question_multi_select SET order_num = CASE access_key
    WHEN 'strengths' THEN 2 WHEN 'company_stage' THEN 4
    WHEN 'industries' THEN 7 WHEN 'risk_appetite' THEN 9 END
WHERE course_phase_id = :'ceo_app_phase';

UPDATE application_question_file_upload SET order_num = 13
WHERE course_phase_id = :'ceo_app_phase' AND access_key = 'cv';

COMMIT;

SELECT order_num, kind, access_key, title FROM (
  SELECT order_num, 'text'   AS kind, access_key, title FROM application_question_text        WHERE course_phase_id = :'ceo_app_phase'
  UNION ALL SELECT order_num, 'select', access_key, title FROM application_question_multi_select WHERE course_phase_id = :'ceo_app_phase'
  UNION ALL SELECT order_num, 'file',   access_key, title FROM application_question_file_upload  WHERE course_phase_id = :'ceo_app_phase'
) q ORDER BY order_num;
