--
-- Minimal fixture for the student enrollments route test.
--
-- The default student_test.sql only creates the `student` table, but
-- GetStudentEnrollments joins the course/participation/phase tables. This dump
-- adds just enough of that schema (plus one student enrolled in two courses) to
-- exercise the enrollments handler end to end.
--

SET client_encoding = 'UTF8';

CREATE TYPE gender AS ENUM ('male', 'female', 'diverse', 'prefer_not_to_say');
CREATE TYPE course_type AS ENUM ('lecture', 'seminar', 'practical course');
CREATE TYPE pass_status AS ENUM ('passed', 'failed', 'not_assessed');

CREATE TABLE student (
    id uuid NOT NULL PRIMARY KEY,
    first_name varchar(50),
    last_name varchar(50),
    email varchar(255),
    gender gender NOT NULL
);

CREATE TABLE course (
    id uuid NOT NULL PRIMARY KEY,
    name text NOT NULL,
    start_date date,
    end_date date,
    semester_tag text,
    course_type course_type NOT NULL,
    ects integer,
    student_readable_data jsonb DEFAULT '{}'::jsonb,
    long_description text
);

CREATE TABLE course_participation (
    id uuid NOT NULL PRIMARY KEY,
    course_id uuid NOT NULL,
    student_id uuid NOT NULL
);

CREATE TABLE course_phase_type (
    id uuid NOT NULL PRIMARY KEY,
    name text NOT NULL
);

CREATE TABLE course_phase (
    id uuid NOT NULL PRIMARY KEY,
    course_id uuid NOT NULL,
    name text,
    is_initial_phase boolean NOT NULL,
    course_phase_type_id uuid NOT NULL
);

CREATE TABLE course_phase_graph (
    from_course_phase_id uuid NOT NULL,
    to_course_phase_id uuid NOT NULL
);

CREATE TABLE course_phase_participation (
    id uuid NOT NULL PRIMARY KEY,
    course_participation_id uuid NOT NULL,
    course_phase_id uuid NOT NULL,
    pass_status pass_status DEFAULT 'not_assessed'::pass_status,
    last_modified timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

-- One student enrolled in two courses: ss25-ios and ws24-android.
INSERT INTO student (id, first_name, last_name, email, gender)
VALUES ('3a774200-39a7-4656-bafb-92b7210a93c1', 'Niclas', 'Heun', 'niclas.heun@tum.de', 'male');

INSERT INTO course_phase_type (id, name)
VALUES ('30000000-0000-0000-0000-000000000000', 'Application');

INSERT INTO course (id, name, start_date, end_date, semester_tag, course_type, ects, long_description)
VALUES
    ('11111111-1111-1111-1111-111111111111', 'ios', '2025-04-01', '2025-07-31', 'ss25', 'practical course', 10, 'iOS practical course'),
    ('22222222-2222-2222-2222-222222222222', 'android', '2024-10-01', '2025-02-28', 'ws24', 'practical course', 10, 'Android practical course');

INSERT INTO course_phase (id, course_id, name, is_initial_phase, course_phase_type_id)
VALUES
    ('1a000000-0000-0000-0000-000000000000', '11111111-1111-1111-1111-111111111111', 'Application', true, '30000000-0000-0000-0000-000000000000'),
    ('2a000000-0000-0000-0000-000000000000', '22222222-2222-2222-2222-222222222222', 'Application', true, '30000000-0000-0000-0000-000000000000');

INSERT INTO course_participation (id, course_id, student_id)
VALUES
    ('1b000000-0000-0000-0000-000000000000', '11111111-1111-1111-1111-111111111111', '3a774200-39a7-4656-bafb-92b7210a93c1'),
    ('2b000000-0000-0000-0000-000000000000', '22222222-2222-2222-2222-222222222222', '3a774200-39a7-4656-bafb-92b7210a93c1');
