// Known values from the shared seed (seed/core.sql, applied by the stack's
// `seed` service once the servers have migrated). When the seed changes, update
// these. Course phase TYPE ids are not listed: the core server creates those at
// startup with random UUIDs, so they are resolved by name at runtime.

export const SEEDED_COURSES = {
  iPraktikum: {
    id: 'd7307be2-d3dc-496e-86f0-643bff6cc1c8',
    name: 'iPraktikum',
    semesterTag: 'ios2425',
  },
  iPraktikumTest: {
    id: 'e12ffe63-448d-4469-a840-1699e9b328d1',
    name: 'iPraktikum-Test',
    semesterTag: 'ios2425',
  },
  testCourse: {
    id: 'be780b32-a678-4b79-ae1c-80071771d254',
    name: 'TestCourse',
    semesterTag: 'ios2425',
  },
  // A course with a full phase graph, participations, and course-scoped roles.
  // Name is hyphen-free so the split_part('-') role parsing in the course-list
  // query resolves it correctly.
  fullCourse: {
    id: 'c0000001-0000-0000-0000-000000000001',
    name: 'iPraktikumFull',
    semesterTag: 'ios2425',
  },
}

// The demo org. Its Admin and Member are the Keycloak users `org-admin` and
// `org-member`, through the realm's /Orgs/demo-chair groups.
export const SEEDED_ORG = {
  id: '7a000001-0000-0000-0000-000000000001',
  name: 'Demo Chair',
  slug: 'demo-chair',
  // The details seed/core.sql gives the org, for tests that change and restore them
  details: {
    name: 'Demo Chair',
    school: 'School of Computation, Information and Technology',
    university: 'Technical University of Munich',
    website: 'https://aet.cit.tum.de',
    contactEmail: 'demo-chair@example.com',
  },
}

// Total non-template courses present in the seed: the four fixture courses below,
// `iPraktikumWelcome` (which owns the welcome-text Application phase), and
// `iPraktikumDemo`, the populated demo course the seed adds for local
// development. No spec asserts against the demo course.
export const SEEDED_COURSE_COUNT = 6

// An open Application phase on iPraktikum (applicationEndDate in the far future),
// so the application file-upload endpoints accept uploads.
export const OPEN_APPLICATION_PHASE_ID = 'aaaa1111-0000-0000-0000-0000000000a1'

// Application phase on its own course (only one initial phase is allowed per
// course), owned by the welcome-text spec because that spec edits the phase's
// welcomeText and would otherwise clobber the shared application fixtures.
export const WELCOME_TEXT_COURSE_ID = 'c0000003-0000-0000-0000-000000000003'
export const WELCOME_TEXT_PHASE_ID = 'd0000030-0000-0000-0000-000000000030'

// The seeded welcomeText, including the markup DOMPurify must strip. `html` is
// the literal seeded in seed/core.sql, so a spec that edits it can restore it.
export const SEEDED_WELCOME_TEXT = {
  paragraph: 'Welcome to the PROMPT e2e welcome course.',
  linkName: 'Course handbook',
  linkHref: 'https://example.com/handbook',
  xssMarker: '__welcomeTextXss',
  html:
    '<p>Welcome to the PROMPT e2e welcome course.</p>' +
    '<p><a href="https://example.com/handbook">Course handbook</a></p>' +
    '<script>window.__welcomeTextXss=1</script>' +
    '<img src="x" onerror="window.__welcomeTextXss=1">',
}

export const SEEDED_STUDENT = {
  id: '3869f209-9a21-4595-ae0e-bc6d6a3e2d63',
  firstName: 'Niclas',
  lastName: 'Heun',
  email: 'niclas.heun@tum.de',
  matriculationNumber: '03711126',
}

// Self Team Allocation phase on iPraktikum (follows the Application phase).
// The Keycloak users `student` / `student2` are enrolled participants.
export const SELF_TEAM_ALLOCATION_PHASE_ID = 'aaaa2222-0000-0000-0000-0000000000a2'

// Self Team Allocation phase on TestCourse with NO participants: requests by
// the e2e students must be rejected (negative auth fixture).
export const SELF_TEAM_ALLOCATION_FOREIGN_PHASE_ID = 'aaaa3333-0000-0000-0000-0000000000a3'

// Standalone Self Team Allocation phase owned by the lecturer-overview spec
// (no graph edge, navigate by URL): teams formed there never collide with the
// student journey's phase when spec files run in parallel workers.
export const SELF_TEAM_ALLOCATION_OVERVIEW_PHASE_ID = 'aaaa4444-0000-0000-0000-0000000000a4'

// Standalone Self Team Allocation phase on fullCourse (no graph edge, navigate by
// URL): course-editor leads Team Lovelace (Stan + Selma) and Team Turing (Niclas)
// under the tutor id ledTutorId, and Team Hamilton (Test Test) has no tutor.
export const SELF_TEAM_ALLOCATION_TUTOR_SCOPE = {
  phaseId: 'aaaa7777-0000-0000-0000-0000000000a7',
  ledTutorId: 'a0000005-0000-0000-0000-000000000005',
  teams: {
    lovelace: { id: '2d000001-0000-0000-0000-000000000001', name: 'Team Lovelace' },
    turing: { id: '2d000002-0000-0000-0000-000000000002', name: 'Team Turing' },
    hamilton: { id: '2d000003-0000-0000-0000-000000000003', name: 'Team Hamilton' },
  },
}

// Students matching the Keycloak users (see e2e/keycloak/realm.json attributes).
export const SEEDED_PHASE_STUDENTS = {
  student: { firstName: 'Stan', lastName: 'Stan' },
  student2: { firstName: 'Selma', lastName: 'Second' },
}

// The linear phase graph on SEEDED_COURSES.fullCourse, in order.
export const FULL_COURSE_PHASES = {
  application: { id: 'd0000001-0000-0000-0000-000000000001', type: 'Application' },
  interview: { id: 'd0000002-0000-0000-0000-000000000002', type: 'Interview' },
  matching: { id: 'd0000003-0000-0000-0000-000000000003', type: 'Matching' },
  teamAllocation: { id: 'd0000004-0000-0000-0000-000000000004', type: 'Team Allocation' },
  assessment: { id: 'd0000005-0000-0000-0000-000000000005', type: 'Assessment' },
}

// Standalone Team Allocation phase on fullCourse (no graph edge, navigate by
// URL), owned by the matching journey. Stan + Selma participate; the journey
// creates teams, matches, saves and publishes here, isolated from the graph
// Team Allocation phase (FULL_COURSE_PHASES.teamAllocation) used by the smoke /
// API specs so parallel Playwright files never clobber allocations.
export const TEAM_ALLOCATION_JOURNEY_PHASE_ID = 'b3000001-0000-0000-0000-000000000001'

// Standalone Team Allocation phases on fullCourse (no graph edge), one per
// mutating spec file, Stan + Selma participate in each. Students only see the
// survey until the first publish and a publish cannot be taken back, so the
// survey (`student`) and the placement (`placement`) of the student journey get
// a phase each. `setup` belongs to the setup spec, `live` to the live
// collaboration spec, `gating` to the API spec's publish gating checks and
// `variants` to the settings variants spec.
export const TEAM_ALLOCATION_STUDENT_PHASE_ID = 'b3000003-0000-0000-0000-000000000003'
export const TEAM_ALLOCATION_PHASES = {
  placement: 'b3000009-0000-0000-0000-000000000009',
  setup: 'b3000006-0000-0000-0000-000000000006',
  live: 'b3000007-0000-0000-0000-000000000007',
  gating: 'b3000008-0000-0000-0000-000000000008',
  variants: 'b300000a-0000-0000-0000-00000000000a',
}

// Team Allocation phase on TestCourse with NO participants: requests by the e2e
// students must be rejected (negative auth fixture).
export const TEAM_ALLOCATION_FOREIGN_PHASE_ID = 'b3000002-0000-0000-0000-000000000002'

// Standalone Team Allocation phase on fullCourse behind TUTOR_SCOPE_PARTICIPANTS:
// course-editor leads Team Lovelace (Stan + Selma) and Team Turing (Niclas) under
// the tutor id ledTutorId, a coach also tutors Team Lovelace, and Team Hamilton
// (Test Test) has no tutor. It feeds ASSESSMENT_FIXTURE_PHASES.tutorScope, so a
// spec that changes the lead (tutor-teams.spec.ts) must restore it afterwards.
export const TEAM_ALLOCATION_TUTOR_SCOPE = {
  phaseId: 'b3000004-0000-0000-0000-000000000004',
  ledTutorId: 'a0000005-0000-0000-0000-000000000005',
  teams: {
    lovelace: { id: '3a000003-0000-0000-0000-000000000003', name: 'Team Lovelace' },
    turing: { id: '3a000004-0000-0000-0000-000000000004', name: 'Team Turing' },
    hamilton: { id: '3a000006-0000-0000-0000-000000000006', name: 'Team Hamilton' },
  },
}

// Standalone Assessment phases on fullCourse (no graph edges, so they are not
// in the course sidebar — navigate by URL). One phase per spec file, so release
// state and schema locking never leak between parallel Playwright files:
// the graph-tail assessment phase above is used by the lecturer journey + smoke,
// `visibility` by the student-visibility spec (Stan + Selma participate),
// `selfEvaluation` by the self-evaluation spec (Stan participates),
// `print` by the print spec (Stan participates), `gradeExport` by the grade
// export spec (Stan participates), and `evaluationOnly` by the evaluation-only
// spec (Stan participates), which flips assessment_enabled off. `tutorScope`
// also serves the participant navigation spec, which only reads it. `tutorResults`
// belongs to the tutor results spec: Stan + Selma participate, and its teams come
// from TEAM_ALLOCATION_TUTOR_SCOPE, so course-editor is their tutor.
// `tutorNavigation` belongs to the tutor navigation spec: no participants, and its
// teams come from TEAM_ALLOCATION_TUTOR_SCOPE, whose two tutors fill three rows.
export const ASSESSMENT_FIXTURE_PHASES = {
  visibility: 'd0000006-0000-0000-0000-000000000006',
  selfEvaluation: 'd0000007-0000-0000-0000-000000000007',
  print: 'd0000009-0000-0000-0000-000000000009',
  gradeExport: 'd0000012-0000-0000-0000-000000000012',
  evaluationOnly: 'd0000013-0000-0000-0000-000000000013',
  tutorScope: 'd0000018-0000-0000-0000-000000000018',
  otherTutor: 'd0000019-0000-0000-0000-000000000019',
  tutorResults: 'd000001a-0000-0000-0000-00000000001a',
  tutorNavigation: 'd000001b-0000-0000-0000-00000000001b',
}

// The tutor record course-editor (Eduard Eduard, login co69edt) has in
// TEAM_ALLOCATION_TUTOR_SCOPE: the id students evaluate as their tutor.
export const TUTOR_SCOPE_TUTOR = {
  name: 'Eduard Eduard',
  id: 'a0000005-0000-0000-0000-000000000005',
}

// Participants of ASSESSMENT_FIXTURE_PHASES.tutorScope. Its teams come from the
// standalone Team Allocation phase TEAM_ALLOCATION_TUTOR_SCOPE.phaseId, where
// course-editor is a project lead of Team Lovelace and Team Turing (not Team
// Hamilton) and New Test user is unallocated.
export const TUTOR_SCOPE_PARTICIPANTS = {
  ownTeam: [
    {
      name: 'Stan Stan',
      courseParticipationId: 'a0000001-0000-0000-0000-000000000001',
      team: 'Team Lovelace',
    },
    {
      name: 'Selma Second',
      courseParticipationId: 'ca000008-0000-4000-8000-000000000008',
      team: 'Team Lovelace',
    },
    {
      name: 'Niclas Heun',
      courseParticipationId: 'a0000002-0000-0000-0000-000000000002',
      team: 'Team Turing',
    },
  ],
  hidden: [
    { name: 'Test Test', courseParticipationId: 'a0000004-0000-0000-0000-000000000004' },
    { name: 'New Test user', courseParticipationId: 'a0000006-0000-0000-0000-000000000006' },
  ],
}

// Assessment phase on TestCourse with NO participants: requests by the e2e
// students must be rejected (negative auth fixture).
export const ASSESSMENT_FOREIGN_PHASE_ID = 'd0000008-0000-0000-0000-000000000008'

// Standalone Matching phase on fullCourse (no graph edge, navigate by URL),
// owned by the matching lecturer re-import spec. Stan + Selma participate, each
// carrying a `score` in restricted_data; the re-import flips their pass_status
// to passed, so this phase is isolated from the graph Matching phase
// (FULL_COURSE_PHASES.matching) used by the smoke / student / API specs.
export const MATCHING_JOURNEY_PHASE_ID = 'd000000e-0000-0000-0000-00000000000e'

// Interview phase on TestCourse with NO participants: requests by the e2e
// users must be rejected (negative auth fixture). The main interview phase is
// FULL_COURSE_PHASES.interview (graph phase on fullCourse with participants).
export const INTERVIEW_FOREIGN_PHASE_ID = 'aaaa6666-0000-0000-0000-0000000000a6'

// Certificate phase appended to the tail of the iPraktikumFull graph (after
// Assessment). Left unconfigured, so it hosts the module-federation smoke test
// and the side-effect-free API-auth reads without colliding with the journeys.
export const CERTIFICATE_PHASES = {
  graphTail: 'd000000d-0000-0000-0000-00000000000d',
}

// Standalone Certificate phases on fullCourse (no graph edges, navigate by
// URL). One phase per mutating spec file so template/release-date state and
// download recording never leak between parallel Playwright files:
// `lecturer` hosts the lecturer journey (template + release + participants),
// `student` the student self-download journey, and `studentPageText` the
// instructor download-page message (Stan participates in all three).
export const CERTIFICATE_FIXTURE_PHASES = {
  lecturer: 'd000000a-0000-0000-0000-00000000000a',
  student: 'd000000b-0000-0000-0000-00000000000b',
  studentPageText: 'd0000016-0000-0000-0000-000000000016',
}

// Certificate phase on TestCourse with NO participants: requests by the e2e
// students must be rejected (negative auth fixture).
export const CERTIFICATE_FOREIGN_PHASE_ID = 'd000000c-0000-0000-0000-00000000000c'

// Standalone Presentation phase on fullCourse used to verify that the
// presentation remote and same-origin API proxy load together.
export const PRESENTATION_PHASE_ID = 'd0000014-0000-0000-0000-000000000014'

// The student mapping to the Keycloak `student` role user (Stan); participates in
// every phase of fullCourse. Course access is DB-derived (matriculation + university
// login), not a Keycloak role. Same student row as SEEDED_PHASE_STUDENTS.student.
export const FULL_COURSE_STUDENT = {
  id: 'e0000005-0000-0000-0000-000000000005',
  courseParticipationId: 'a0000001-0000-0000-0000-000000000001',
  matriculationNumber: '00000005',
  universityLogin: 'no42tum',
  firstName: 'Stan',
  lastName: 'Stan',
  email: 'pgdp_enjoyer@example.com',
  currentSemester: 3,
}

// Two stable identities among the seeded course_phase_participations on
// FULL_COURSE_PHASES.application (six in total). The participants list asserts
// these by identity — never by row count — so parallel specs and reruns never
// collide.
export const FULL_COURSE_APPLICATION_PARTICIPANTS = {
  stan: { firstName: 'Stan', lastName: 'Stan', email: 'pgdp_enjoyer@example.com' },
  maxMustermann: {
    id: '23bf3123-4f0d-473c-9ef5-d0333e29fe9a',
    firstName: 'Max',
    lastName: 'Mustermann',
    email: 'max.mustermann@tum.de',
  },
}

// The student mapping to the Keycloak `student2` user (Selma); enrolled in
// fullCourse and participating in the assessment visibility fixture phase.
export const FULL_COURSE_STUDENT2 = {
  id: 'a5000007-0000-4000-8000-000000000007',
  courseParticipationId: 'ca000008-0000-4000-8000-000000000008',
  matriculationNumber: '00000007',
  universityLogin: 'st70two',
  firstName: 'Selma',
  lastName: 'Second',
  email: 'second_student@example.com',
}

// Course-scoped Keycloak roles for fullCourse, assigned in e2e/keycloak/realm.json.
// `lecturer` + `course-lecturer` hold the Lecturer role; `course-editor` holds Editor.
export const FULL_COURSE_ROLES = {
  lecturer: 'ios2425-iPraktikumFull-Lecturer',
  editor: 'ios2425-iPraktikumFull-Editor',
}

// Standalone Example phase on fullCourse (no graph edge, navigate by URL). The
// example phase is a minimal placeholder module: it hosts the module-federation
// smoke test and the lecturer-only info API-auth read.
export const EXAMPLE_PHASE_ID = 'd000000f-0000-0000-0000-00000000000f'

// Example phase on TestCourse: the e2e course-lecturer holds a role scoped to
// iPraktikumFull only, so its info endpoint must reject them (negative auth
// fixture).
export const EXAMPLE_FOREIGN_PHASE_ID = 'd0000010-0000-0000-0000-000000000010'

// Standalone Infrastructure Setup phase on fullCourse (no graph edge, navigate by
// URL). Hosts the module-federation smoke test and the lecturer journey.
export const INFRASTRUCTURE_SETUP_PHASE_ID = 'd0000017-0000-0000-0000-000000000017'

// CLOSED Application phase on TestCourse (applicationEndDate in the past):
// the public apply endpoints must reject it (GET 404, POST 400).
export const CLOSED_APPLICATION_PHASE_ID = 'aaaa5555-0000-0000-0000-0000000000a5'

// Required text question on FULL_COURSE_PHASES.application; every application
// posted to that phase must answer it.
export const FULL_COURSE_APPLICATION_QUESTION = {
  id: 'ab000001-0000-0000-0000-000000000001',
  title: 'Motivation',
}

// Standalone import-mode Application phase on fullCourse (applicationMode=import). The public apply
// endpoints must not serve it (GET 404) while the CSV import endpoint accepts batches. Owned by the
// application-import API spec.
export const IMPORT_APPLICATION_PHASE_ID = 'd0000011-0000-0000-0000-000000000011'

export const CUSTOM_SCORES_APPLICATION = {
  phaseId: 'd0000015-0000-0000-0000-000000000015',
  scoreName: 'Exercise Score',
  scoredApplicant: { email: 'pgdp_enjoyer@example.com', score: '87.5' },
  unscoredApplicant: { email: 'second_student@example.com' },
}

// Privacy (GDPR) fixtures. Both subjects are owned exclusively by the privacy
// suite, because those journeys delete the subject they operate on.
export const PRIVACY_SUBJECTS = {
  // Maps to the Keycloak user `privacy-student`; the deletion-approval spec
  // requests its own deletion and an admin approves it, so it disappears.
  deletionApproval: {
    id: 'e0000009-0000-0000-0000-000000000009',
    firstName: 'Priya',
    lastName: 'Vacy',
    name: 'Priya Vacy',
    email: 'privacy_subject@example.com',
  },
  // No Keycloak account. last_modified is 2015, so it is the only student the
  // "not modified in N years" filter can select.
  inactive: {
    id: 'e0000010-0000-0000-0000-000000000010',
    firstName: 'Ida',
    lastName: 'Inactive',
    name: 'Ida Inactive',
    email: 'inactive_subject@example.com',
  },
}
