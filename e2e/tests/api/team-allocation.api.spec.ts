import { request } from '@playwright/test'
import { test, expect } from '../../src/fixtures/api'
import { BASE_URL, TEAM_ALLOCATION_API } from '../../src/env'
import {
  FULL_COURSE_PHASES,
  FULL_COURSE_STUDENT,
  TEAM_ALLOCATION_FOREIGN_PHASE_ID,
  TEAM_ALLOCATION_PHASES,
  TEAM_ALLOCATION_TUTOR_SCOPE,
  TUTOR_SCOPE_PARTICIPANTS,
} from '../../src/data/constants'
import {
  applyOps,
  asLecturer,
  createTeam,
  getWorkspace,
  publishMatching,
  resetMatching,
  saveMatching,
  Team,
} from '../team-allocation/helpers'

// The team allocation server is reached on the browser origin through the e2e
// nginx proxy (same path prefix as prod Traefik). prompt-sdk auth answers 401
// for missing tokens and 403 for valid tokens lacking the required role. All
// checks are side-effect-free (reads, plus writes that auth rejects or that
// find nothing to change) on the graph and the tutor scope Team Allocation
// phases, so this file cannot interfere with the journey specs (which own their
// own standalone phases).
const phaseUrl = (phaseId: string, path: string) =>
  `${BASE_URL}${TEAM_ALLOCATION_API}/course_phase/${phaseId}/${path}`

const PHASE_ID = FULL_COURSE_PHASES.teamAllocation.id

test.describe('team allocation API auth', () => {
  test('rejects unauthenticated requests', async () => {
    const anon = await request.newContext()
    try {
      const res = await anon.get(phaseUrl(PHASE_ID, 'team'))
      expect(res.status()).toBe(401)
    } finally {
      await anon.dispose()
    }
  })

  test('rejects a student on a lecturer-only endpoint', async ({ apiAs }) => {
    const api = await apiAs('student')
    const res = await api.get(phaseUrl(PHASE_ID, 'skill'))
    expect(res.status()).toBe(403)
  })

  test('rejects a student creating a team', async ({ apiAs }) => {
    const api = await apiAs('student')
    const res = await api.post(phaseUrl(PHASE_ID, 'team'), { data: { teamNames: ['nope'] } })
    expect(res.status()).toBe(403)
  })

  test('accepts an enrolled student on the team list', async ({ apiAs }) => {
    const api = await apiAs('student')
    const res = await api.get(phaseUrl(PHASE_ID, 'team'))
    expect(res.status()).toBe(200)
  })

  test('accepts an enrolled student on the allocation list', async ({ apiAs }) => {
    const api = await apiAs('student')
    const res = await api.get(phaseUrl(PHASE_ID, 'allocation'))
    expect(res.status()).toBe(200)
  })

  test('rejects a student on a phase of a course they are not enrolled in', async ({ apiAs }) => {
    const api = await apiAs('student')
    const res = await api.get(phaseUrl(TEAM_ALLOCATION_FOREIGN_PHASE_ID, 'allocation'))
    expect(res.status()).toBe(403)
  })
})

// course-editor leads two teams of the tutor scope phase. Allocations are the
// lecturer's decision: the tutor reads the teams they lead but writes nothing.
test.describe('team allocation API tutor access', () => {
  const { phaseId, teams } = TEAM_ALLOCATION_TUTOR_SCOPE
  const ownTeamId = teams.lovelace.id
  const ownTeamParticipationIds = TUTOR_SCOPE_PARTICIPANTS.ownTeam.map(
    (p) => p.courseParticipationId,
  )
  const [ownMember] = ownTeamParticipationIds
  // New Test user is the only participant of the phase without an allocation.
  const unallocated = TUTOR_SCOPE_PARTICIPANTS.hidden.find((p) => p.name === 'New Test user')
  if (!unallocated) throw new Error('the tutor scope fixture lost its unallocated participant')
  const unallocatedParticipationId = unallocated.courseParticipationId

  test('lets a tutor read only their own team allocations', async ({ apiAs }) => {
    const api = await apiAs('course-editor')
    const res = await api.get(phaseUrl(phaseId, 'allocation'))
    expect(res.status()).toBe(200)

    const allocations = (await res.json()) as { courseParticipationID: string }[]
    expect(allocations.map((a) => a.courseParticipationID).sort()).toEqual(
      [...ownTeamParticipationIds].sort(),
    )
  })

  test('rejects a tutor changing an allocation of their own team', async ({ apiAs }) => {
    const api = await apiAs('course-editor')

    const assign = await api.put(phaseUrl(phaseId, `allocation/${unallocatedParticipationId}`), {
      data: { teamID: ownTeamId },
    })
    expect(assign.status()).toBe(403)

    const reassign = await api.put(phaseUrl(phaseId, `allocation/${ownMember}`), {
      data: { teamID: ownTeamId },
    })
    expect(reassign.status()).toBe(403)

    const remove = await api.delete(phaseUrl(phaseId, `allocation/${ownMember}`))
    expect(remove.status()).toBe(403)

    const unchanged = await api.get(phaseUrl(phaseId, `allocation/${ownMember}`))
    expect(unchanged.status()).toBe(200)
    expect(await unchanged.json()).toEqual({ teamAllocation: ownTeamId })
  })

  test('admits a lecturer to the allocation write routes', async ({ apiAs }) => {
    const api = await apiAs('course-lecturer')
    // The participant has no allocation, so the handler answers 404 without
    // changing the shared fixture. Its error body tells that 404 apart from one
    // the proxy would return for a route that never reached the server.
    const res = await api.delete(phaseUrl(phaseId, `allocation/${unallocatedParticipationId}`))
    expect(res.status()).toBe(404)
    expect(await res.json()).toEqual({ error: 'allocation not found' })
  })
})

// The matching routes: lecturers work on the draft, students only read their own
// published placement. Every request here is a read, or a write auth rejects or a
// dry run, so the graph phase stays untouched.
test.describe('team allocation matching API auth', () => {
  type Route = { method: 'get' | 'post' | 'put'; path: string }
  const lecturerRoutes: Route[] = [
    { method: 'get', path: 'matching/workspace' },
    { method: 'get', path: 'matching/config' },
    { method: 'put', path: 'matching/config' },
    { method: 'get', path: 'matching/attributes' },
    { method: 'get', path: 'matching/constraints' },
    { method: 'post', path: 'matching/ops' },
    { method: 'post', path: 'matching/run' },
    { method: 'post', path: 'matching/save' },
    { method: 'get', path: 'matching/publish/preview' },
    { method: 'post', path: 'matching/publish' },
    { method: 'post', path: 'matching/waitlist/close' },
    { method: 'post', path: 'team/import?dryRun=true' },
  ]

  test('rejects unauthenticated requests', async () => {
    const anon = await request.newContext()
    try {
      const routes: Route[] = [...lecturerRoutes, { method: 'get', path: 'matching/me' }]
      for (const { method, path } of routes) {
        const res = await anon[method](phaseUrl(PHASE_ID, path), { data: {} })
        expect(res.status(), `${method} ${path}`).toBe(401)
      }
    } finally {
      await anon.dispose()
    }
  })

  test('rejects students and tutors on the lecturer routes', async ({ apiAs }) => {
    for (const role of ['student', 'course-editor'] as const) {
      const api = await apiAs(role)
      for (const { method, path } of lecturerRoutes) {
        const res = await api[method](phaseUrl(PHASE_ID, path), { data: {} })
        expect(res.status(), `${role} ${method} ${path}`).toBe(403)
      }
    }
  })

  test('rejects a lecturer and a student on a phase of another course', async ({ apiAs }) => {
    const lecturer = await apiAs('course-lecturer')
    const workspace = await lecturer.get(
      phaseUrl(TEAM_ALLOCATION_FOREIGN_PHASE_ID, 'matching/workspace'),
    )
    expect(workspace.status()).toBe(403)

    const student = await apiAs('student')
    const me = await student.get(phaseUrl(TEAM_ALLOCATION_FOREIGN_PHASE_ID, 'matching/me'))
    expect(me.status()).toBe(403)
  })

  test('admits a lecturer', async ({ apiAs }) => {
    const api = await apiAs('course-lecturer')
    for (const path of [
      'matching/workspace',
      'matching/config',
      'matching/attributes',
      'matching/constraints',
      'matching/me',
    ]) {
      expect((await api.get(phaseUrl(PHASE_ID, path))).status(), path).toBe(200)
    }
    const dryRun = await api.post(phaseUrl(PHASE_ID, 'team/import?dryRun=true'), {
      data: { csv: 'name,minSize,maxSize\nE2E Dry Run,1,2' },
    })
    expect(dryRun.status()).toBe(200)
    expect(await dryRun.json()).toMatchObject({ created: 1, errors: [] })
  })
})

// Students see nothing of the matching before it is published, and afterwards
// only the published state, never a saved change that is not published yet.
test.describe.serial('team allocation API publish gating', () => {
  const phaseId = TEAM_ALLOCATION_PHASES.gating
  const TEAM_A = 'E2E Gating A'
  const TEAM_B = 'E2E Gating B'
  const stanId = FULL_COURSE_STUDENT.courseParticipationId
  let teamA: Team
  let teamB: Team

  const moveStanAndSave = (teamId: string) =>
    asLecturer(async (api) => {
      await applyOps(api, phaseId, [{ type: 'move', courseParticipationIds: [stanId], teamId }])
      await saveMatching(api, phaseId)
    })

  test.beforeAll(() =>
    asLecturer(async (api) => {
      await resetMatching(api, phaseId, [TEAM_A, TEAM_B])
      teamA = await createTeam(api, phaseId, TEAM_A)
      teamB = await createTeam(api, phaseId, TEAM_B)
    }),
  )

  test.afterAll(() => asLecturer((api) => resetMatching(api, phaseId, [TEAM_A, TEAM_B])))

  test('hides a saved team from students before the first publish', async ({ apiAs }) => {
    const published = await asLecturer(async (api) => (await getWorkspace(api, phaseId)).published)
    test.skip(published, 'an earlier attempt published this phase')
    await moveStanAndSave(teamA.id)

    const lecturer = await apiAs('course-lecturer')
    const saved = await lecturer.get(phaseUrl(phaseId, `allocation/${stanId}`))
    expect(await saved.json()).toEqual({ teamAllocation: teamA.id })

    const student = await apiAs('student')
    const me = await student.get(phaseUrl(phaseId, 'matching/me'))
    expect(me.status()).toBe(200)
    expect(await me.json()).toMatchObject({ published: false, status: 'none', team: null })
    const allocation = await student.get(phaseUrl(phaseId, `allocation/${stanId}`))
    expect(allocation.status()).toBe(200)
    expect(await allocation.json()).toEqual({ teamAllocation: null })
    const team = await student.get(phaseUrl(phaseId, `team/${teamA.id}`))
    expect(team.status()).toBe(404)
    expect(await team.json()).toEqual({ error: 'the teams are not published yet' })
  })

  test('shows the published team and hides a saved change until the next publish', async ({
    apiAs,
  }) => {
    await moveStanAndSave(teamA.id)
    await asLecturer((api) => publishMatching(api, phaseId))

    const student = await apiAs('student')
    const allocationOf = async () =>
      (await (await student.get(phaseUrl(phaseId, `allocation/${stanId}`))).json()) as {
        teamAllocation: string | null
      }
    const me = await student.get(phaseUrl(phaseId, 'matching/me'))
    expect(await me.json()).toMatchObject({
      published: true,
      status: 'team',
      team: { id: teamA.id, name: TEAM_A },
    })
    expect(await allocationOf()).toEqual({ teamAllocation: teamA.id })
    expect((await student.get(phaseUrl(phaseId, `team/${teamA.id}`))).status()).toBe(200)

    await moveStanAndSave(teamB.id)
    expect(await allocationOf()).toEqual({ teamAllocation: teamA.id })

    await asLecturer((api) => publishMatching(api, phaseId))
    expect(await allocationOf()).toEqual({ teamAllocation: teamB.id })
  })
})
