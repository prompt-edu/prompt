import {
  FULL_COURSE_STUDENT,
  FULL_COURSE_STUDENT2,
  SEEDED_COURSES,
  TEAM_ALLOCATION_PHASES,
  TEAM_ALLOCATION_STUDENT_PHASE_ID,
} from '../../src/data/constants'
import { apiContextFor } from '../../src/fixtures/api'
import { expect, test } from '../../src/fixtures/auth'
import { TeamAllocationPage } from '../../src/pages/TeamAllocationPage'
import {
  applyOps,
  asLecturer,
  createTeam,
  deleteTeamsByName,
  openSurvey,
  phaseUrl,
  publishMatching,
  resetMatching,
  saveMatching,
  type Team,
  updateMatchingConfig,
} from './helpers'

const COURSE_ID = SEEDED_COURSES.fullCourse.id
const stan = FULL_COURSE_STUDENT
const selma = FULL_COURSE_STUDENT2

test.use({ role: 'student' })

// The survey phase is never published: students only see the survey before the first publish.
test.describe('team allocation: student survey', () => {
  const PHASE_ID = TEAM_ALLOCATION_STUDENT_PHASE_ID
  const TEAMS = ['E2E Survey Ada', 'E2E Survey Grace', 'E2E Survey Linus']
  // Long enough to be cut after two lines, so the student opens it with Show more
  const ADA_DESCRIPTION = `Ada builds a compiler for a small teaching language. ${'The team writes the parser, the type checker and the code generator. '.repeat(3)}`
  let teams: Team[]

  test.beforeAll(async () => {
    await asLecturer(async (api) => {
      await deleteTeamsByName(api, PHASE_ID, TEAMS)
      teams = []
      for (const name of TEAMS) {
        const description = name === TEAMS[0] ? ADA_DESCRIPTION : undefined
        teams.push(await createTeam(api, PHASE_ID, name, { description }))
      }
      await updateMatchingConfig(api, PHASE_ID, {
        surveyEnabled: true,
        preferenceMode: 'top_k',
        topK: 2,
        skillsEnabled: false,
      })
      await openSurvey(api, PHASE_ID)
    })
  })

  test('in top-k mode the student ranks exactly k teams', async ({ page }) => {
    const phase = new TeamAllocationPage(page)
    await phase.goto(COURSE_ID, PHASE_ID)
    await phase.expectStudentPageLoaded()
    await phase.expectRankBadges(['1', '2', '-'])
    await expect(page.getByText(/^Ada builds a compiler/)).toBeVisible()
    await page.getByRole('button', { name: 'Show more', exact: true }).click()
    await expect(page.getByRole('button', { name: 'Show less', exact: true })).toHaveAttribute(
      'aria-expanded',
      'true',
    )
    await phase.moveFirstTeamDown()
    await phase.expectRankBadges(['1', '2', '-'])
    await phase.submitSurvey()

    const api = await apiContextFor('student')
    try {
      const res = await api.get(phaseUrl(PHASE_ID, 'survey/answers'))
      expect(res.status()).toBe(200)
      const answers = (await res.json()) as { teamPreferences: { preference: number }[] }
      expect(answers.teamPreferences.map((p) => p.preference).sort()).toEqual([1, 2])

      const tooMany = await api.post(phaseUrl(PHASE_ID, 'survey/answers'), {
        data: {
          teamPreferences: teams.map((team, index) => ({ teamID: team.id, preference: index + 1 })),
          skillResponses: [],
        },
      })
      expect(tooMany.status()).toBe(400)
    } finally {
      await api.dispose()
    }
  })

  test('without a survey the student has nothing to do', async ({ page }) => {
    await asLecturer((api) => updateMatchingConfig(api, PHASE_ID, { surveyEnabled: false }))
    const phase = new TeamAllocationPage(page)
    await phase.goto(COURSE_ID, PHASE_ID)
    await phase.expectStudentPageLoaded()
    await phase.expectNothingToDo()
  })
})

// The placement phase is published by this spec. A publish cannot be taken back,
// so each check first saves a change without publishing it and expects the
// student to still see the earlier state.
test.describe
  .serial('team allocation: student placement', () => {
    const PHASE_ID = TEAM_ALLOCATION_PHASES.placement
    const TEAM_NAME = 'E2E Placement Team'
    let team: Team

    test.beforeAll(async () => {
      await asLecturer(async (api) => {
        await resetMatching(api, PHASE_ID, [TEAM_NAME])
        await updateMatchingConfig(api, PHASE_ID, {
          surveyEnabled: false,
          waitlistAllowed: false,
          showWaitlistPosition: true,
        })
        team = await createTeam(api, PHASE_ID, TEAM_NAME)
      })
    })

    test.afterAll(() => asLecturer((api) => resetMatching(api, PHASE_ID, [TEAM_NAME])))

    test('the team card shows only after the publish, with the members', async ({ page }) => {
      const phase = new TeamAllocationPage(page)
      await asLecturer(async (api) => {
        await applyOps(api, PHASE_ID, [
          {
            type: 'move',
            courseParticipationIds: [stan.courseParticipationId, selma.courseParticipationId],
            teamId: team.id,
          },
        ])
        await saveMatching(api, PHASE_ID)
      })
      await phase.goto(COURSE_ID, PHASE_ID)
      await phase.expectStudentPageLoaded()
      await expect(
        page.getByText(/^You are not placed in a team$|^Nothing to do for now$/),
      ).toBeVisible()
      await expect(page.getByText(`Your team: ${TEAM_NAME}`)).toHaveCount(0)

      await asLecturer((api) => publishMatching(api, PHASE_ID))
      await page.reload()
      await phase.expectTeamPlacement(TEAM_NAME, [
        `${stan.firstName} ${stan.lastName}`,
        `${selma.firstName} ${selma.lastName}`,
      ])
    })

    test('the waitlist position shows after the next publish', async ({ page }) => {
      const phase = new TeamAllocationPage(page)
      await asLecturer(async (api) => {
        await updateMatchingConfig(api, PHASE_ID, { waitlistAllowed: true })
        await applyOps(api, PHASE_ID, [
          { type: 'waitlist', courseParticipationIds: [stan.courseParticipationId] },
        ])
        await saveMatching(api, PHASE_ID)
      })
      await phase.goto(COURSE_ID, PHASE_ID)
      await phase.expectTeamPlacement(TEAM_NAME, [`${stan.firstName} ${stan.lastName}`])

      await asLecturer((api) => publishMatching(api, PHASE_ID))
      await page.reload()
      await phase.expectWaitlistPlacement(1, 1)
    })
  })
