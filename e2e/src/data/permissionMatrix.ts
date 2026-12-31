// Data-driven role x surface authorization matrix. Adding a surface is one entry
// in SURFACES; the browser and API specs both derive their cases from it.
//
// Authorization model (servers/core/permissionValidation): denials return 403,
// missing/invalid token returns 401, and there is no implicit admin bypass -
// admin only passes where PromptAdmin is an explicitly allowed role. The frontend
// PermissionRestriction renders the shared UnauthorizedPage ("Access Denied") when
// the current role lacks the route's permissions for the current course.

import { Role } from './roles'
import {
  SEEDED_COURSES,
  SELF_TEAM_ALLOCATION_PHASE_ID,
  FULL_COURSE_PHASES,
  SEEDED_STUDENT,
  SEEDED_ORG,
} from './constants'

// The task roles (student2 is an extra journey user, not part of the matrix). The
// org roles hold nothing but their role in SEEDED_ORG.
export const MATRIX_ROLES: Role[] = [
  'admin',
  'lecturer',
  'course-lecturer',
  'course-editor',
  'student',
  'org-admin',
  'org-member',
]

const ORG_ROLES: Role[] = ['org-admin', 'org-member']

// Course that holds every course-scoped role in the seed, so allowed cases resolve.
export const PRIMARY_COURSE = SEEDED_COURSES.fullCourse

// fullCourse's Application phase (mailing) and an iPraktikum phase the student is
// enrolled in (student self-participation).
const MAILING_PHASE_ID = FULL_COURSE_PHASES.application.id
const STUDENT_PHASE_ID = SELF_TEAM_ALLOCATION_PHASE_ID

export interface Surface {
  name: string
  browser?: {
    path: (courseId: string) => string
    heading: string // the page <h1> rendered when authorized
    // extra text asserted on the allowed side when the <h1> is a generic page title
    // (e.g. a section header) so the surface still proves its own content rendered
    assertText?: string
    allowed: Role[]
    // roles the browser case is not generated for, with the reason; the API case still runs
    notProbed?: { roles: Role[]; reason: string }
  }
  api?: {
    method?: 'GET' | 'PUT' // default GET
    path: (courseId: string) => string
    allowed: Role[]
    allowedStatus?: number // default: any 2xx; mailing probe -> 400
    invalidBody?: string // malformed body for the allowed-side probe (mailing)
    blockedReason?: string // appended to blocked test titles for clarity
  }
}

export const SURFACES: Surface[] = [
  {
    name: 'courses list',
    // The management console loads the list for every user, so org roles open it too;
    // it holds no course for them.
    browser: {
      path: () => '/management/courses',
      heading: 'Courses',
      allowed: ['admin', 'lecturer', 'course-lecturer', 'course-editor', 'student', ...ORG_ROLES],
    },
    api: {
      path: () => '/api/courses/',
      allowed: ['admin', 'lecturer', 'course-lecturer', 'course-editor', 'student', ...ORG_ROLES],
    },
  },
  {
    name: 'student list',
    browser: {
      path: () => '/management/students',
      heading: 'Students',
      allowed: ['admin', 'lecturer'],
    },
    api: {
      path: () => '/api/students/',
      allowed: ['admin', 'lecturer'],
    },
  },
  {
    name: 'student detail',
    browser: {
      path: () => `/management/students/${SEEDED_STUDENT.id}`,
      heading: `${SEEDED_STUDENT.firstName} ${SEEDED_STUDENT.lastName}`,
      allowed: ['admin', 'lecturer'],
    },
    api: {
      path: () => `/api/students/${SEEDED_STUDENT.id}`,
      allowed: ['admin', 'lecturer'],
    },
  },
  {
    name: 'study programs',
    browser: {
      path: () => '/management/admin/study-programs',
      heading: 'Study Programs',
      allowed: ['admin'],
    },
    api: {
      path: () => '/api/study-programs/student-counts',
      allowed: ['admin'],
    },
  },
  {
    name: 'orgs',
    browser: {
      path: () => '/management/admin/orgs',
      heading: 'Orgs',
      allowed: ['admin'],
    },
    api: {
      path: () => '/api/orgs/',
      allowed: ['admin'],
    },
  },
  {
    // The admin console's page of one org, with its hierarchy and deletion.
    name: 'org administration',
    browser: {
      path: () => `/management/admin/orgs/${SEEDED_ORG.id}`,
      heading: SEEDED_ORG.name,
      assertText: 'Danger Zone',
      allowed: ['admin'],
    },
  },
  {
    // The org's own page behind the "My Org" sidebar entry. PROMPT admins hold no org
    // role and use the admin console's page instead; nesting grants nothing.
    name: 'own org',
    browser: {
      path: () => `/management/org/${SEEDED_ORG.id}`,
      heading: SEEDED_ORG.name,
      allowed: ORG_ROLES,
    },
    api: {
      path: () => `/api/orgs/${SEEDED_ORG.id}`,
      allowed: ['admin', ...ORG_ROLES],
    },
  },
  {
    name: 'org members',
    api: {
      path: () => `/api/orgs/${SEEDED_ORG.id}/members`,
      allowed: ['admin', 'org-admin'],
    },
  },
  {
    // The picker that adds course staff and org members. Any course's Lecturer and any org's
    // Admin may search, as the search has no course or org context.
    name: 'keycloak user search',
    api: {
      path: () => '/api/keycloak/users/search?q=ad',
      allowed: ['admin', 'lecturer', 'course-lecturer', 'org-admin'],
    },
  },
  {
    name: 'course settings',
    browser: {
      path: (courseId) => `/management/course/${courseId}/settings`,
      heading: 'Settings',
      allowed: ['admin', 'lecturer', 'course-lecturer'],
    },
  },
  {
    // API read of course data - editors may read it even though they cannot open
    // the Settings page (page guard is Admin+Lecturer, API read also allows Editor).
    // Students read it without restrictedData, e.g. for the course name on a certificate.
    name: 'course detail',
    api: {
      path: (courseId) => `/api/courses/${courseId}`,
      allowed: ['admin', 'lecturer', 'course-lecturer', 'course-editor', 'student'],
    },
  },
  {
    name: 'phase config',
    browser: {
      path: (courseId) => `/management/course/${courseId}/configurator`,
      heading: 'Course Configurator',
      allowed: ['admin', 'lecturer', 'course-lecturer'],
    },
    api: {
      path: (courseId) => `/api/courses/${courseId}/phase_graph`,
      allowed: ['admin', 'lecturer', 'course-lecturer'],
    },
  },
  {
    name: 'mailing',
    browser: {
      // Mailing config moved into the Application settings page; the <h1> is now the
      // generic page title, so assert the mailing section's own control too.
      path: (courseId) => `/management/course/${courseId}/${MAILING_PHASE_ID}/settings`,
      heading: 'Application Settings',
      assertText: 'E-Mail Settings',
      allowed: ['admin', 'lecturer', 'course-lecturer'],
      notProbed: {
        roles: ORG_ROLES,
        reason: 'they see no course, so the phase route stops at "Phase not found" before its guard',
      },
    },
    api: {
      // A malformed body proves auth passed (400 after BindJSON) without sending
      // mail; blocked roles never reach BindJSON (403 in the middleware first).
      method: 'PUT',
      path: () => `/api/mailing/${MAILING_PHASE_ID}`,
      allowed: ['admin', 'lecturer', 'course-lecturer'],
      allowedStatus: 400,
      invalidBody: 'not-json',
    },
  },
  {
    name: 'student self-participation',
    api: {
      path: () => `/api/course_phases/${STUDENT_PHASE_ID}/participations/self`,
      allowed: ['student'],
      blockedReason: 'no implicit admin bypass',
    },
  },
]

// A role scoped to PRIMARY_COURSE must be denied on courses it has no role in.
// Only surfaces the role is *allowed* on for PRIMARY_COURSE are listed, so each
// case is a genuine isolation signal rather than a blanket denial.
//
// Caveat: keep cross-course surfaces to DIRECT guarded routes (course settings /
// phase config). Phase routes (`/:courseId/:phaseId/*`) resolve the phase through
// PhaseRouterMapping first and render "Phase not found" for an inaccessible course
// before PermissionRestriction runs - so a phase/mailing cross-course row would
// need a different assertion.
export interface CrossCourseCase {
  role: Role
  course: { id: string; name: string }
  surfaces: string[]
}

export const CROSS_COURSE: CrossCourseCase[] = [
  { role: 'course-editor', course: SEEDED_COURSES.testCourse, surfaces: ['course detail'] },
  { role: 'student', course: SEEDED_COURSES.testCourse, surfaces: ['course detail'] },
  { role: 'course-lecturer', course: SEEDED_COURSES.testCourse, surfaces: ['course settings', 'course detail', 'phase config'] },
]
