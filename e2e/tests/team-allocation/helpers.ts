import type { APIRequestContext, APIResponse } from '@playwright/test'
import { getMailpitMessages } from '../../src/data/mailpit'
import { BASE_URL, TEAM_ALLOCATION_API } from '../../src/env'
import { apiContextFor } from '../../src/fixtures/api'

export interface Team {
  id: string
  name: string
  minSize: number | null
  maxSize: number | null
}

// The allocation router's read shape: one course participation and the team it
// was allocated to.
export interface ParticipationAllocation {
  courseParticipationID: string
  teamAllocation: string
}

export interface MailTemplate {
  subject: string
  content: string
}

export interface MatchingConfigInput {
  surveyEnabled: boolean
  preferenceMode: 'none' | 'top_k' | 'all'
  topK: number
  skillsEnabled: boolean
  preferenceWeight: number
  constraintWeight: number
  waitlistAllowed: boolean
  seatPriority: 'level' | 'lot'
  showWaitlistPosition: boolean
  levelSource: 'assessment' | 'application' | 'none'
  cardAttributes: string[]
  timeLimitSeconds: number
  publishMail: MailTemplate
  changeMail: MailTemplate
}

interface MatchingConfig extends MatchingConfigInput {
  lotSeed: number
  updatedAt: string
}

export interface Placement {
  courseParticipationId: string
  teamId: string | null
  waitlistPosition: number | null
  locked: boolean
}

export interface Workspace {
  version: number
  savedVersion: number | null
  published: boolean
  unsavedChanges: number
  teams: Team[]
  placements: Placement[]
  exclusions: { courseParticipationId: string; teamId: string }[]
}

export type Op =
  | { type: 'move'; courseParticipationIds: string[]; teamId: string | null }
  | { type: 'waitlist'; courseParticipationIds: string[] }
  | { type: 'lock'; courseParticipationIds: string[]; locked: boolean }
  | { type: 'exclude'; courseParticipationId: string; teamId: string; excluded: boolean }
  | { type: 'reset'; scope: 'unlocked' | 'saved' }

export interface PublishResult {
  mailed: number
  mailFailures: number
  passed: number
}

export const phaseUrl = (phaseId: string, path: string) =>
  `${BASE_URL}${TEAM_ALLOCATION_API}/course_phase/${phaseId}/${path}`

async function ok(res: APIResponse, what: string): Promise<APIResponse> {
  if (!res.ok()) throw new Error(`${what} failed: ${res.status()} ${await res.text()}`)
  return res
}

// Runs fn with a course-lecturer API context and disposes it afterwards.
export async function asLecturer<T>(fn: (api: APIRequestContext) => Promise<T>): Promise<T> {
  const api = await apiContextFor('course-lecturer')
  try {
    return await fn(api)
  } finally {
    await api.dispose()
  }
}

// Opens the survey (start in the past, deadline in the future), so the student
// page renders the form instead of "Survey Not Available".
export async function openSurvey(api: APIRequestContext, phaseId: string): Promise<void> {
  const now = Date.now()
  await ok(
    await api.put(phaseUrl(phaseId, 'survey/timeframe'), {
      data: {
        timeframeSet: true,
        surveyStart: new Date(now - 24 * 60 * 60 * 1000).toISOString(),
        surveyDeadline: new Date(now + 24 * 60 * 60 * 1000).toISOString(),
      },
    }),
    'set survey timeframe',
  )
}

export async function getTeams(api: APIRequestContext, phaseId: string): Promise<Team[]> {
  const res = await ok(await api.get(phaseUrl(phaseId, 'team')), 'GET teams')
  const body = (await res.json()) as { teams: Team[] | null }
  return body.teams ?? []
}

export async function createTeam(
  api: APIRequestContext,
  phaseId: string,
  name: string,
  fields: { minSize?: number; maxSize?: number; description?: string } = {},
): Promise<Team> {
  const res = await api.post(phaseUrl(phaseId, 'team'), { data: { teamNames: [name], ...fields } })
  if (res.status() !== 201) {
    throw new Error(`create team failed: ${res.status()} ${await res.text()}`)
  }
  const team = (await getTeams(api, phaseId)).find((t) => t.name === name)
  if (!team) throw new Error(`created team "${name}" not found`)
  return team
}

export async function deleteTeamsByName(
  api: APIRequestContext,
  phaseId: string,
  names: string[],
): Promise<void> {
  for (const team of (await getTeams(api, phaseId)).filter((t) => names.includes(t.name))) {
    await ok(await api.delete(phaseUrl(phaseId, `team/${team.id}`)), `delete team ${team.name}`)
  }
}

export async function deleteValueListsByName(
  api: APIRequestContext,
  phaseId: string,
  names: string[],
): Promise<void> {
  const res = await ok(await api.get(phaseUrl(phaseId, 'matching/value-lists')), 'list value lists')
  const lists = (await res.json()) as { id: string; name: string }[]
  for (const list of lists.filter((l) => names.includes(l.name))) {
    await ok(
      await api.delete(phaseUrl(phaseId, `matching/value-lists/${list.id}`)),
      `delete value list ${list.name}`,
    )
  }
}

export async function getAllocations(
  api: APIRequestContext,
  phaseId: string,
): Promise<ParticipationAllocation[]> {
  const res = await ok(await api.get(phaseUrl(phaseId, 'allocation')), 'GET allocations')
  return (await res.json()) as ParticipationAllocation[]
}

// The team id inside the `teamAllocation` envelope the SDK resolution reads, or
// null without a team. Students get the published team only.
export async function getAllocatedTeamId(
  api: APIRequestContext,
  phaseId: string,
  courseParticipationId: string,
): Promise<string | null> {
  const res = await ok(
    await api.get(phaseUrl(phaseId, `allocation/${courseParticipationId}`)),
    'GET allocation',
  )
  return ((await res.json()) as { teamAllocation: string | null }).teamAllocation
}

export async function getMatchingConfig(
  api: APIRequestContext,
  phaseId: string,
): Promise<MatchingConfigInput> {
  const res = await ok(await api.get(phaseUrl(phaseId, 'matching/config')), 'GET config')
  const {
    lotSeed: _lotSeed,
    updatedAt: _updatedAt,
    ...input
  } = (await res.json()) as MatchingConfig
  return input
}

// Writes the config with the given changes; the server takes the whole config.
export async function updateMatchingConfig(
  api: APIRequestContext,
  phaseId: string,
  changes:
    | Partial<MatchingConfigInput>
    | ((current: MatchingConfigInput) => Partial<MatchingConfigInput>),
): Promise<MatchingConfigInput> {
  const current = await getMatchingConfig(api, phaseId)
  const next: MatchingConfigInput = {
    ...current,
    ...(typeof changes === 'function' ? changes(current) : changes),
  }
  await ok(await api.put(phaseUrl(phaseId, 'matching/config'), { data: next }), 'PUT config')
  return next
}

export interface ConstraintInput {
  teamIds: string[]
  attributeKey: string
  operator: 'eq' | 'neq' | 'gte' | 'lte'
  value: string
  min: number | null
  max: number | null
  hard: boolean
}

export async function createConstraint(
  api: APIRequestContext,
  phaseId: string,
  input: ConstraintInput,
): Promise<void> {
  await ok(
    await api.post(phaseUrl(phaseId, 'matching/constraints'), {
      data: { weight: 10, origin: 'project', active: true, ...input },
    }),
    'create constraint',
  )
}

export async function getWorkspace(api: APIRequestContext, phaseId: string): Promise<Workspace> {
  const res = await ok(await api.get(phaseUrl(phaseId, 'matching/workspace')), 'GET workspace')
  return (await res.json()) as Workspace
}

export async function applyOps(api: APIRequestContext, phaseId: string, ops: Op[]): Promise<void> {
  await ok(await api.post(phaseUrl(phaseId, 'matching/ops'), { data: { ops } }), 'POST ops')
}

export async function saveMatching(api: APIRequestContext, phaseId: string): Promise<void> {
  await ok(await api.post(phaseUrl(phaseId, 'matching/save')), 'save')
}

export async function publishMatching(
  api: APIRequestContext,
  phaseId: string,
  sendMail = false,
): Promise<PublishResult> {
  const res = await ok(
    await api.post(phaseUrl(phaseId, 'matching/publish'), { data: { sendMail } }),
    'publish',
  )
  return (await res.json()) as PublishResult
}

// Sends every student back to the pool and deletes the given teams. Locks and
// exclusions go first, as a reset keeps locked students in their team. A team
// with saved or published members cannot be deleted, so the empty draft is saved
// and, once students saw a publish, published (mailing only when asked to).
export async function resetMatching(
  api: APIRequestContext,
  phaseId: string,
  teamNames: string[],
  sendMail = false,
): Promise<void> {
  const workspace = await getWorkspace(api, phaseId)
  const locked = workspace.placements.filter((p) => p.locked).map((p) => p.courseParticipationId)
  const ops: Op[] = workspace.exclusions.map((e) => ({
    type: 'exclude',
    courseParticipationId: e.courseParticipationId,
    teamId: e.teamId,
    excluded: false,
  }))
  if (locked.length > 0) ops.push({ type: 'lock', courseParticipationIds: locked, locked: false })
  ops.push({ type: 'reset', scope: 'unlocked' })
  await applyOps(api, phaseId, ops)
  await saveMatching(api, phaseId)
  if (workspace.published) await publishMatching(api, phaseId, sendMail)
  await deleteTeamsByName(api, phaseId, teamNames)
}

const participationsPath = (phaseId: string) => `/api/course_phases/${phaseId}/participations`

export async function getPassStatus(
  api: APIRequestContext,
  phaseId: string,
  courseParticipationId: string,
): Promise<string | undefined> {
  const res = await ok(await api.get(participationsPath(phaseId)), 'GET participations')
  const body = (await res.json()) as {
    participations: { courseParticipationID: string; passStatus: string }[]
  }
  return body.participations.find((p) => p.courseParticipationID === courseParticipationId)
    ?.passStatus
}

export async function resetPassStatuses(
  api: APIRequestContext,
  phaseId: string,
  courseParticipationIds: string[],
): Promise<void> {
  await ok(
    await api.put(participationsPath(phaseId), {
      data: courseParticipationIds.map((courseParticipationID) => ({
        courseParticipationID,
        coursePhaseID: phaseId,
        passStatus: 'not_assessed',
        restrictedData: {},
        studentReadableData: {},
      })),
    }),
    'reset pass statuses',
  )
}

// The sorted recipients of the captured mails whose subject contains the marker.
export async function mailRecipients(marker: string): Promise<string[]> {
  return (await getMailpitMessages())
    .filter((m) => m.Subject.includes(marker))
    .flatMap((m) => m.To.map((to) => to.Address.toLowerCase()))
    .sort()
}
