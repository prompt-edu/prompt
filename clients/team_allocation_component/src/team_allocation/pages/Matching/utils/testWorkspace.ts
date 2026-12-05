import type {
  Constraint,
  MatchingStudent,
  MatchingTeam,
  Placement,
  Workspace,
} from '../../../interfaces/matching'

// Builders for the logic tests

export const student = (
  id: string,
  attributes: Record<string, string[]> = {},
  extra: Partial<MatchingStudent> = {},
): MatchingStudent => ({
  courseParticipationId: id,
  studentId: `s-${id}`,
  firstName: id.toUpperCase(),
  lastName: 'Test',
  email: `${id}@example.com`,
  gender: null,
  nationality: null,
  studyProgram: null,
  studyDegree: null,
  semester: null,
  level: 0,
  surveySubmitted: false,
  preferences: [],
  attributes,
  ...extra,
})

export const team = (id: string, minSize: number | null = null, maxSize: number | null = null) =>
  ({ id, name: `Team ${id}`, minSize, maxSize }) satisfies MatchingTeam

export const constraint = (id: string, extra: Partial<Constraint> = {}): Constraint => ({
  id,
  createdAt: '2026-12-01T00:00:00Z',
  teamIds: [],
  attributeKey: 'gender',
  operator: 'eq',
  value: 'female',
  values: [],
  min: 1,
  max: null,
  every: false,
  hard: false,
  weight: 50,
  origin: 'matching',
  active: true,
  ...extra,
})

export const inTeam = (id: string, teamId: string, locked = false): Placement => ({
  courseParticipationId: id,
  teamId,
  waitlistPosition: null,
  waitlistManual: false,
  locked,
  changeSource: null,
  changedBy: null,
})

export const onWaitlist = (id: string, position: number): Placement => ({
  courseParticipationId: id,
  teamId: null,
  waitlistPosition: position,
  waitlistManual: false,
  locked: false,
  changeSource: null,
  changedBy: null,
})

export const workspace = (extra: Partial<Workspace>): Workspace => ({
  version: 1,
  savedVersion: null,
  published: false,
  lastSavedAt: null,
  lastPublishedAt: null,
  lastRunAt: null,
  constraintsChangedAt: null,
  unsavedChanges: 0,
  unpublishedChanges: 0,
  config: {
    surveyEnabled: true,
    preferenceMode: 'all',
    topK: 3,
    skillsEnabled: false,
    preferenceWeight: 50,
    constraintWeight: 50,
    waitlistAllowed: false,
    seatPriority: 'level',
    showWaitlistPosition: true,
    levelSource: 'assessment',
    cardAttributes: [],
    timeLimitSeconds: 20,
    publishMail: { subject: '', content: '' },
    changeMail: { subject: '', content: '' },
    lotSeed: 1,
    updatedAt: '2026-12-01T00:00:00Z',
  },
  teams: [],
  constraints: [],
  valueLists: [],
  attributes: [],
  students: [],
  placements: [],
  exclusions: [],
  run: null,
  presence: [],
  ...extra,
})
