import { apiContextFor, expect, test } from '../../src/fixtures/api'
import { cleanupCourses, createCourseViaApi, getCourseById, uniqueSuffix } from '../courses/helpers'
import {
  type ConstraintInput,
  createConstraint,
  createTeam,
  getMatchingConfig,
  getTeams,
  phaseUrl,
  updateMatchingConfig,
} from './helpers'

// A course copy takes the general settings of a Team Allocation phase. Teams differ in every
// course, so they stay behind together with their own rules. The spec builds its own course with
// one Team Allocation phase, so the fixture phases other specs change are never copied.
test.describe('course copy of a team allocation phase', () => {
  let sourceId: string | undefined
  let copyId: string | undefined

  test.afterAll(async () => {
    await cleanupCourses(copyId, sourceId)
  })

  test('copies config, skills and rules for every project, but no teams', async () => {
    const suffix = uniqueSuffix(test.info().workerIndex)
    const admin = await apiContextFor('admin')
    try {
      sourceId = await createCourseViaApi(admin, {
        name: `E2ETaCopySource${suffix}`,
        semesterTag: `e2etacopysrc${suffix}`,
      })
      const types = (await (await admin.get('/api/course_phase_types')).json()) as {
        id: string
        name: string
      }[]
      const typeId = types.find((t) => t.name === 'Team Allocation')?.id
      expect(typeId, 'Team Allocation phase type').toBeTruthy()
      const created = await admin.post(`/api/course_phases/course/${sourceId}`, {
        data: {
          name: 'Team Allocation',
          isInitialPhase: false,
          restrictedData: {},
          studentReadableData: {},
          coursePhaseTypeID: typeId,
        },
      })
      expect(created.status(), await created.text()).toBe(201)
      const phaseId = ((await created.json()) as { id: string }).id

      const skillRes = await admin.post(phaseUrl(phaseId, 'skill'), {
        data: { skillNames: ['Swift'] },
      })
      expect(skillRes.ok(), await skillRes.text()).toBeTruthy()
      const [skill] = (await (await admin.get(phaseUrl(phaseId, 'skill'))).json()) as {
        id: string
        name: string
      }[]
      await updateMatchingConfig(admin, phaseId, {
        preferenceMode: 'top_k',
        topK: 2,
        skillsEnabled: true,
        cardAttributes: [`skill:${skill.id}`],
      })
      const team = await createTeam(admin, phaseId, 'Team Apollo', { minSize: 2, maxSize: 4 })
      const rule = (teamIds: string[], attributeKey: string): ConstraintInput => ({
        teamIds,
        attributeKey,
        operator: 'gte',
        value: '3',
        min: 1,
        max: null,
        hard: true,
      })
      await createConstraint(admin, phaseId, rule([], `skill:${skill.id}`))
      await createConstraint(admin, phaseId, rule([team.id], 'level'))

      const copied = await admin.post(`/api/courses/${sourceId}/copy`, {
        data: {
          name: `E2ETaCopyTarget${suffix}`,
          semesterTag: `e2etacopytgt${suffix}`,
          startDate: '2026-04-01',
          endDate: '2026-09-30',
          template: false,
        },
      })
      expect(copied.status(), await copied.text()).toBe(201)
      copyId = ((await copied.json()) as { id: string }).id

      const course = await getCourseById(admin, copyId)
      const target = course.coursePhases.find((p) => p.coursePhaseType === 'Team Allocation')
      if (!target) throw new Error('the copy has no Team Allocation phase')
      const targetId = target.id

      expect(await getTeams(admin, targetId)).toEqual([])

      const copiedSkills = (await (await admin.get(phaseUrl(targetId, 'skill'))).json()) as {
        id: string
        name: string
      }[]
      expect(copiedSkills.map((s) => s.name)).toEqual(['Swift'])
      const copiedSkillKey = `skill:${copiedSkills[0].id}`

      const config = await getMatchingConfig(admin, targetId)
      expect(config.preferenceMode).toBe('top_k')
      expect(config.topK).toBe(2)
      expect(config.cardAttributes).toEqual([copiedSkillKey])

      const constraints = (await (
        await admin.get(phaseUrl(targetId, 'matching/constraints'))
      ).json()) as { teamIds: string[]; attributeKey: string; origin: string }[]
      expect(
        constraints.map(({ teamIds, attributeKey, origin }) => ({ teamIds, attributeKey, origin })),
      ).toEqual([{ teamIds: [], attributeKey: copiedSkillKey, origin: 'project' }])
    } finally {
      await admin.dispose()
    }
  })
})
