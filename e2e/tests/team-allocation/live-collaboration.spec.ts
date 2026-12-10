import {
  FULL_COURSE_STUDENT,
  SEEDED_COURSES,
  TEAM_ALLOCATION_PHASES,
} from '../../src/data/constants'
import { authFile, expect, test } from '../../src/fixtures/auth'
import { TeamMatchingPage } from '../../src/pages/TeamMatchingPage'
import { asLecturer, createTeam, resetMatching } from './helpers'

const PHASE_ID = TEAM_ALLOCATION_PHASES.live
const COURSE_ID = SEEDED_COURSES.fullCourse.id
const TEAM_NAME = 'E2E Live Team'
const STAN = `${FULL_COURSE_STUDENT.firstName} ${FULL_COURSE_STUDENT.lastName}`

test.use({ role: 'course-lecturer' })

// Two lecturers on the same board: changes reach the other one through the
// server-sent events of the matching, streamed through the e2e nginx.
test.describe('team allocation: live collaboration', () => {
  test.beforeAll(() =>
    asLecturer(async (api) => {
      await resetMatching(api, PHASE_ID, [TEAM_NAME])
      await createTeam(api, PHASE_ID, TEAM_NAME)
    }),
  )

  test.afterAll(() => asLecturer((api) => resetMatching(api, PHASE_ID, [TEAM_NAME])))

  test('a move on one board shows up on the other', async ({ page, browser }) => {
    const otherContext = await browser.newContext({ storageState: authFile('course-lecturer') })
    try {
      const mine = new TeamMatchingPage(page)
      const theirs = new TeamMatchingPage(await otherContext.newPage())
      for (const board of [mine, theirs]) {
        await board.goto(COURSE_ID, PHASE_ID)
        await board.expectLoaded()
      }
      await expect(theirs.card(STAN, theirs.bottomPanel())).toBeVisible()

      await mine.moveWithKeyboard(STAN, TEAM_NAME)
      await expect(mine.card(STAN, mine.column(TEAM_NAME))).toBeVisible()
      await expect(theirs.card(STAN, theirs.column(TEAM_NAME))).toBeVisible({ timeout: 15_000 })
      await expect(theirs.card(STAN, theirs.bottomPanel())).toBeHidden()
    } finally {
      await otherContext.close()
    }
  })
})
