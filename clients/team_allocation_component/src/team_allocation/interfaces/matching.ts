export type PreferenceMode = 'none' | 'top_k' | 'all'
export type SeatPriority = 'level' | 'lot'
export type LevelSource = 'assessment' | 'application' | 'none'
export type ConstraintOperator = 'eq' | 'neq' | 'gte' | 'lte' | 'in' | 'inList'
export type AttributeType = 'category' | 'multi' | 'level' | 'number' | 'language'
export type AttributeSource = 'profile' | 'application' | 'phase' | 'survey'

export interface MailTemplate {
  subject: string
  content: string
}

export interface MatchingConfigInput {
  surveyEnabled: boolean
  preferenceMode: PreferenceMode
  topK: number
  skillsEnabled: boolean
  preferenceWeight: number
  constraintWeight: number
  waitlistAllowed: boolean
  seatPriority: SeatPriority
  showWaitlistPosition: boolean
  levelSource: LevelSource
  cardAttributes: string[] // at most 2 attribute keys
  timeLimitSeconds: number
  publishMail: MailTemplate
  changeMail: MailTemplate
}
export interface MatchingConfig extends MatchingConfigInput {
  lotSeed: number
  updatedAt: string
}

export interface AttributeValue {
  value: string
  label: string
  count: number
}
export interface AttributeDef {
  key: string
  label: string
  type: AttributeType
  source: AttributeSource
  values: AttributeValue[]
}

export interface ConstraintInput {
  teamIds: string[] // empty = every team
  attributeKey: string
  operator: ConstraintOperator
  value: string // the value list id for inList, empty for in
  values: string[] // the accepted values of in
  min: number | null
  max: number | null
  every: boolean // every member must match, min and max are null then
  hard: boolean
  weight: number
  origin: 'project' | 'matching' // create only
  source?: 'manual' | 'import' // create only, missing means manual
  active: boolean
}
export interface ValueListInput {
  name: string
  attributeKey: 'nationality'
  values: string[]
}
export interface ValueList extends ValueListInput {
  id: string
}

export interface Constraint extends ConstraintInput {
  id: string
  createdAt: string
}

export interface MatchingTeam {
  id: string
  name: string
  minSize: number | null
  maxSize: number | null
}

export interface TeamPreference {
  teamId: string
  rank: number
} // 1 = first choice

export interface MatchingStudent {
  courseParticipationId: string
  studentId: string
  firstName: string
  lastName: string
  email: string
  gender: string | null
  nationality: string | null
  studyProgram: string | null
  studyDegree: string | null
  semester: number | null
  level: number // 0 unknown, 1..5
  surveySubmitted: boolean
  preferences: TeamPreference[]
  attributes: Record<string, string[]>
}

export interface Placement {
  courseParticipationId: string
  teamId: string | null
  waitlistPosition: number | null
  waitlistManual: boolean
  locked: boolean
  changeSource: 'manual' | 'run' | 'migration' | null
  changedBy: string | null // display name of whoever changed the row last by hand
}
export interface Exclusion {
  courseParticipationId: string
  teamId: string
}

export interface Actor {
  userId: string
  name: string
}

export type Op =
  | { type: 'move'; courseParticipationIds: string[]; teamId: string | null } // null = pool; keeps lock only when moving to a team
  | { type: 'waitlist'; courseParticipationIds: string[]; position?: number } // append, or insert at 1-based position (marks manual)
  | { type: 'lock'; courseParticipationIds: string[]; locked: boolean } // only students in a team can be locked
  | { type: 'exclude'; courseParticipationId: string; teamId: string; excluded: boolean } // excluding the current team moves the student to the pool
  | { type: 'reset'; scope: 'unlocked' | 'saved' } // unlocked: pool everyone not locked; saved: draft = saved state

export interface RunStatus {
  id: string
  state: 'running' | 'done' | 'failed' | 'cancelled' | 'applied' | 'discarded'
  startedBy: Actor
  startedAt: string
  finishedAt: string | null
  progress: number // 0..1
  startVersion: number
  stale: boolean
  diagnosis: {
    feasible: boolean
    issues: { kind: string; message: string; constraintId: string | null; teamId: string | null }[]
  }
  proposal: Placement[] | null // only for done
  stats: RunStats | null
  violations: {
    constraintId: string | null
    teamId: string
    hard: boolean
    count: number
    min: number | null
    max: number | null
  }[]
  error: string | null
}
export interface RunStats {
  assigned: number
  unassigned: number
  waitlisted: number
  rankHistogram: number[]
  hardViolations: number
  softPenalty: number
}
export interface ApplyResult {
  version: number
  kept: string[]
  stats: RunStats
}

export interface Workspace {
  version: number
  savedVersion: number | null
  published: boolean
  lastSavedAt: string | null
  lastPublishedAt: string | null
  lastRunAt: string | null
  constraintsChangedAt: string | null
  unsavedChanges: number // students whose draft differs from the saved state
  unpublishedChanges: number // students whose saved state differs from the published one
  config: MatchingConfig
  teams: MatchingTeam[]
  constraints: Constraint[]
  valueLists: ValueList[]
  attributes: AttributeDef[]
  students: MatchingStudent[]
  placements: Placement[] // one per student with a draft row
  exclusions: Exclusion[]
  run: RunStatus | null
  presence: Actor[]
}

export interface PublishPreview {
  firstPublish: boolean
  unsavedChanges: number
  /** Emails a publish with mails on would send now, failed ones from before included. */
  mails: number
  newlyPlaced: number
  changedTeam: number
  removed: number
  waitlisted: number
  unchanged: number
  unplaced: number
  removedButPassed: string[] // courseParticipationIds
}
export interface PublishResult {
  publishedAt: string
  mailed: number
  mailFailures: number
  passed: number
}

export interface MyPlacement {
  published: boolean
  surveyEnabled: boolean
  status: 'team' | 'waitlist' | 'none'
  team: { id: string; name: string; members: { firstName: string; lastName: string }[] } | null
  waitlistPosition: number | null // null when hidden by config
  waitlistTotal: number | null
}

export interface SaveResult {
  savedVersion: number
  lastSavedAt: string
  allocations: number
  waitlist: number
}
