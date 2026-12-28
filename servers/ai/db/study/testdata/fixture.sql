-- Nine tutors over four course phases (5, 2, 1 and 1), nine successful calls, one call of every
-- other outcome, and two calls the aggregate must leave out (another template version with one
-- tutor, and a call before the study period).
INSERT INTO ai_call (id, course_phase_id, actor_id, actor_role, issuer, caller_service, feature, template,
                     template_version, requested_model, served_model, provider, outcome, prompt_tokens,
                     completion_tokens, streamed, server_version, requested_at, first_token_at, completed_at)
SELECT ('00000000-0000-0000-0000-0000000000' || call.number)::uuid,
       ('11111111-0000-0000-0000-00000000000' || call.phase)::uuid,
       'tutor-' || call.tutor,
       'CourseEditor',
       'https://keycloak.test/realms/prompt',
       'assessment',
       'assessment.action_item_suggestions',
       'action_item_suggestions',
       call.template_version,
       'study-model',
       CASE WHEN call.outcome = 'success' THEN 'study-model' END,
       'logos',
       call.outcome,
       call.prompt_tokens,
       call.completion_tokens,
       true,
       'test',
       call.requested_at::timestamptz,
       call.requested_at::timestamptz + call.first_token_ms * interval '1 millisecond',
       call.requested_at::timestamptz + call.total_ms * interval '1 millisecond'
FROM (VALUES ('01', 1, 1, '1', 'success', 300, 100, '2027-02-10 10:01:00+00', 500, 2000),
             ('02', 1, 2, '1', 'success', 400, 120, '2027-02-10 10:02:00+00', 700, 3000),
             ('03', 1, 3, '1', 'success', 500, 140, '2027-02-10 10:03:00+00', 900, 4000),
             ('04', 1, 4, '1', 'success', 600, 160, '2027-02-10 10:04:00+00', 1100, 5000),
             ('05', 1, 5, '1', 'success', 700, 180, '2027-02-10 10:05:00+00', 1300, 6000),
             ('06', 1, 1, '1', 'error', NULL, NULL, '2027-02-10 10:06:00+00', NULL, 1000),
             ('07', 1, 2, '1', 'timeout', NULL, NULL, '2027-02-10 10:07:00+00', NULL, 600000),
             ('08', 1, 3, '1', 'cancelled', NULL, NULL, '2027-02-10 10:08:00+00', 400, 800),
             ('09', 1, 4, '1', 'denied', NULL, NULL, '2027-02-10 10:09:00+00', NULL, 0),
             ('10', 1, 5, '1', 'pending', NULL, NULL, '2027-02-10 10:10:00+00', NULL, NULL),
             ('11', 2, 6, '1', 'success', 800, 200, '2027-02-10 10:11:00+00', 1500, 7000),
             ('12', 2, 7, '1', 'success', 900, 220, '2027-02-10 10:12:00+00', 1700, 8000),
             ('13', 3, 8, '1', 'success', 1000, 240, '2027-02-10 10:13:00+00', 1900, 9000),
             ('14', 4, 9, '1', 'success', 1100, 260, '2027-02-10 10:14:00+00', 2100, 10000),
             ('15', 1, 1, '2', 'success', 5000, 5000, '2027-02-10 10:15:00+00', 100, 200),
             ('16', 1, 1, '1', 'success', 5000, 5000, '2027-01-15 10:00:00+00', 100, 200))
         AS call (number, phase, tutor, template_version, outcome, prompt_tokens, completion_tokens,
                  requested_at, first_token_ms, total_ms);

INSERT INTO ai_call_subject (call_id, course_participation_id)
SELECT ('00000000-0000-0000-0000-0000000000' || subject.call)::uuid,
       ('22222222-0000-0000-0000-00000000000' || subject.student)::uuid
FROM (VALUES ('01', 1), ('02', 2), ('03', 3), ('04', 4), ('05', 1), ('06', 5), ('07', 5), ('08', 5), ('10', 5),
             ('11', 6), ('12', 7), ('13', 8), ('14', 9), ('15', 1), ('16', 1)) AS subject (call, student);

-- Every call but 05 was shown at 11:00; the decisions follow after the given number of seconds.
INSERT INTO ai_call_event (call_id, actor_id, type, data, created_at)
SELECT id, actor_id, 'shown', '{}', '2027-02-10 11:00:00+00'
FROM ai_call
WHERE outcome = 'success'
  AND id <> '00000000-0000-0000-0000-000000000005';

INSERT INTO ai_call_event (call_id, actor_id, type, data, created_at)
SELECT ai_call.id,
       ai_call.actor_id,
       decision.type,
       CASE WHEN decision.edit_distance IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('editDistance', decision.edit_distance) END,
       '2027-02-10 11:00:00+00'::timestamptz + decision.seconds * interval '1 second'
FROM (VALUES ('01', 'accepted', NULL, 10),
             ('01', 'edited', 4, 30),
             ('01', 'rejected', NULL, 60),
             ('02', 'edited', 40, 20),
             ('03', 'rejected', NULL, 40),
             ('03', 'rejected', NULL, 50),
             ('11', 'accepted', NULL, 5),
             ('12', 'edited', 150, 100),
             ('13', 'accepted', NULL, 15),
             ('14', 'rejected', NULL, 25),
             ('15', 'accepted', NULL, 1),
             ('16', 'accepted', NULL, 1)) AS decision (call, type, edit_distance, seconds)
         JOIN ai_call ON ai_call.id = ('00000000-0000-0000-0000-0000000000' || decision.call)::uuid;

INSERT INTO ai_call_event (call_id, actor_id, type, data, created_at)
VALUES ('00000000-0000-0000-0000-000000000005', 'admin-1', 'content_viewed', '{}', '2027-02-11 09:00:00+00');
