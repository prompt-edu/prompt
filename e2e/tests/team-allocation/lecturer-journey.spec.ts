import {
  FULL_COURSE_STUDENT,
  FULL_COURSE_STUDENT2,
  SEEDED_COURSES,
  TEAM_ALLOCATION_JOURNEY_PHASE_ID,
} from '../../src/data/constants'
import { expect, test } from '../../src/fixtures/auth'
import { TeamAllocationPage } from '../../src/pages/TeamAllocationPage'
import { TeamMatchingPage } from '../../src/pages/TeamMatchingPage'
import {
  asLecturer,
  createConstraint,
  createTeam,
  getAllocatedTeamId,
  getPassStatus,
  mailRecipients,
  resetMatching,
  resetPassStatuses,
  type Team,
  updateMatchingConfig,
} from './helpers'

const PHASE_ID = TEAM_ALLOCATION_JOURNEY_PHASE_ID
const COURSE_ID = SEEDED_COURSES.fullCourse.id
const ALPHA = 'E2E Matching Alpha'
const BETA = 'E2E Matching Beta'
const stan = FULL_COURSE_STUDENT
const selma = FULL_COURSE_STUDENT2
const STAN = `${stan.firstName} ${stan.lastName}`
const SELMA = `${selma.firstName} ${selma.lastName}`

// Each publish gets its own subject marker, so the mails of one publish can be
// told apart from earlier ones (and from earlier attempts of this spec).
const useMarker = (marker: string) =>
  asLecturer((api) =>
    updateMatchingConfig(api, PHASE_ID, (current) => ({
      publishMail: { ...current.publishMail, subject: `${marker} publish` },
      changeMail: { ...current.changeMail, subject: `${marker} change` },
    })),
  )

let alpha: Team
let beta: Team

test.use({ role: 'course-lecturer' })

test.describe('team allocation: matching journey', () => {
  // Publishing cannot be taken back, so the reset publishes an empty allocation
  // once an earlier attempt published. It mails too, so students that attempt
  // mailed are told "no team" again and the next publish mails them as on a
  // fresh stack.
  test.beforeAll(async () => {
    await asLecturer(async (api) => {
      await resetMatching(api, PHASE_ID, [ALPHA, BETA], true)
      await resetPassStatuses(api, PHASE_ID, [
        stan.courseParticipationId,
        selma.courseParticipationId,
      ])
      await updateMatchingConfig(api, PHASE_ID, {
        surveyEnabled: false,
        skillsEnabled: false,
        waitlistAllowed: true,
        seatPriority: 'lot',
        showWaitlistPosition: true,
        levelSource: 'none',
        timeLimitSeconds: 2,
      })
      alpha = await createTeam(api, PHASE_ID, ALPHA, { maxSize: 1 })
      beta = await createTeam(api, PHASE_ID, BETA, { maxSize: 1 })
      await createConstraint(api, PHASE_ID, {
        teamIds: [alpha.id],
        attributeKey: 'gender',
        operator: 'eq',
        value: 'male',
        min: 1,
        max: null,
        hard: true,
      })
    })
  })

  test.afterAll(() => asLecturer((api) => resetMatching(api, PHASE_ID, [ALPHA, BETA])))

  test('lecturer matches, saves, publishes and closes the waitlist', async ({ page }) => {
    test.setTimeout(180_000)
    const matching = new TeamMatchingPage(page)
    const firstMarker = `E2E-${Date.now()}-first`
    await useMarker(firstMarker)

    await test.step('the board shows the projects and the pool', async () => {
      await matching.goto(COURSE_ID, PHASE_ID)
      await matching.expectLoaded()
      await expect(matching.column(ALPHA)).toBeVisible()
      await expect(matching.column(BETA)).toBeVisible()
      await expect(matching.column(ALPHA)).toContainText('0 / 0-1')
      await expect(matching.bottomPanel()).toContainText('2 without team')
      await expect(matching.card(STAN, matching.bottomPanel())).toBeVisible()
      await expect(matching.card(SELMA, matching.bottomPanel())).toBeVisible()
    })

    await test.step('moves a student with the keyboard and locks him', async () => {
      await matching.moveWithKeyboard(STAN, ALPHA)
      await expect(matching.card(STAN, matching.column(ALPHA))).toBeVisible()
      await matching.cardAction(STAN, 'Lock to this project')
      await expect(
        matching.card(STAN, matching.column(ALPHA)).getByLabel('Locked to this team'),
      ).toBeVisible()
    })

    await test.step('moves a student with the menu and excludes her', async () => {
      await matching.moveWithMenu(SELMA, BETA)
      await expect(matching.card(SELMA, matching.column(BETA))).toBeVisible()
      await matching.cardAction(SELMA, 'Never in this project')
      await expect(matching.card(SELMA, matching.column(BETA))).toBeHidden()
      await expect(matching.card(SELMA, matching.bottomPanel())).toBeVisible()
    })

    await test.step('the constraint summary shows the met constraints', async () => {
      await matching.openConstraintSummary()
      const summary = matching.constraintSummary()
      const teamSize = summary.getByRole('row').filter({ hasText: 'Team size' })
      await expect(teamSize).toContainText('Met in 2 of 2 projects')
      const gender = summary.getByRole('row').filter({ hasText: 'Gender' })
      await expect(gender).toContainText('Met in 1 of 1 project')
      await summary.getByRole('button', { name: 'Close' }).first().click()
      await expect(summary).toBeHidden()
    })

    await test.step('a run keeps the lock and the exclusion and waitlists the rest', async () => {
      await matching.distributeAndApply()
      await expect(matching.card(STAN, matching.column(ALPHA))).toBeVisible()
      await matching.showTab('Waitlist')
      await expect(matching.card(SELMA, matching.bottomPanel())).toBeVisible()
    })

    await test.step('save and publish mails both students', async () => {
      await matching.save()
      await matching.openPublish()
      await matching.publish()
      await expect
        .poll(() => mailRecipients(firstMarker), { timeout: 30_000 })
        .toEqual([stan.email, selma.email].sort())
      await asLecturer(async (api) => {
        expect(await getPassStatus(api, PHASE_ID, stan.courseParticipationId)).toBe('passed')
      })
    })

    const secondMarker = `E2E-${Date.now()}-second`
    await useMarker(secondMarker)

    await test.step('closing the waitlist fails the waitlisted student', async () => {
      // The lock moves along between projects.
      await matching.moveWithKeyboard(STAN, BETA)
      await expect(
        matching.card(STAN, matching.column(BETA)).getByLabel('Locked to this team'),
      ).toBeVisible()
      await matching.openPublish()
      await matching.closeWaitlist()
      await asLecturer(async (api) => {
        expect(await getPassStatus(api, PHASE_ID, selma.courseParticipationId)).toBe('failed')
      })
    })

    await test.step('republishing mails only the student whose team changed', async () => {
      await matching.publish()
      // The publish request sends its mails before it answers, so Selma's would be in already.
      await expect
        .poll(() => mailRecipients(secondMarker), { timeout: 30_000 })
        .toEqual([stan.email])
      await asLecturer(async (api) => {
        expect(await getAllocatedTeamId(api, PHASE_ID, stan.courseParticipationId)).toBe(beta.id)
      })
    })

    await test.step('the participants table shows the saved team', async () => {
      const phase = new TeamAllocationPage(page)
      await phase.goto(COURSE_ID, PHASE_ID, '/participants')
      await phase.expectParticipantAllocatedTeam(stan.lastName, BETA)
    })
  })
})
