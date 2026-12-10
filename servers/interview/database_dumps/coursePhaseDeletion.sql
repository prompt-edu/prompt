-- Course phase deletion test data
BEGIN;

-- phase 4179d58a.. is the phase under deletion, phase 5179d58a.. to verify others stay untouched
INSERT INTO interview_slot (id, course_phase_id, start_time, end_time, location, capacity)
VALUES ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', '4179d58a-d00d-4fa7-94a5-397bc69fab02',
        '2026-03-01 09:00:00+00', '2026-03-01 10:00:00+00', 'Room 101', 2),
       ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb', '4179d58a-d00d-4fa7-94a5-397bc69fab02',
        '2026-03-01 10:00:00+00', '2026-03-01 11:00:00+00', 'Room 102', 1),
       ('dddddddd-dddd-dddd-dddd-dddddddddddd', '5179d58a-d00d-4fa7-94a5-397bc69fab03',
        '2026-04-01 09:00:00+00', '2026-04-01 10:00:00+00', 'Room 201', 2);

INSERT INTO interview_assignment (id, interview_slot_id, course_participation_id, course_phase_id)
VALUES ('e1e1e1e1-e1e1-e1e1-e1e1-e1e1e1e1e1e1', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
        '99999999-9999-9999-9999-999999999991', '4179d58a-d00d-4fa7-94a5-397bc69fab02'),
       ('e2e2e2e2-e2e2-e2e2-e2e2-e2e2e2e2e2e2', 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
        '99999999-9999-9999-9999-999999999992', '4179d58a-d00d-4fa7-94a5-397bc69fab02'),
       ('e3e3e3e3-e3e3-e3e3-e3e3-e3e3e3e3e3e3', 'dddddddd-dddd-dddd-dddd-dddddddddddd',
        '99999999-9999-9999-9999-999999999991', '5179d58a-d00d-4fa7-94a5-397bc69fab03');

INSERT INTO interview_review (course_phase_id, course_participation_id, score, interviewer)
VALUES ('4179d58a-d00d-4fa7-94a5-397bc69fab02', '99999999-9999-9999-9999-999999999991', 3, 'Alice'),
       ('4179d58a-d00d-4fa7-94a5-397bc69fab02', '99999999-9999-9999-9999-999999999992', 4, 'Alice'),
       ('5179d58a-d00d-4fa7-94a5-397bc69fab03', '99999999-9999-9999-9999-999999999991', 2, 'Bob');

COMMIT;
