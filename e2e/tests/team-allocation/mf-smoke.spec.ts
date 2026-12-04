import { test, expect } from '../../src/fixtures/auth'
import { TeamMatchingPage } from '../../src/pages/TeamMatchingPage'
import { FULL_COURSE_PHASES, SEEDED_COURSES } from '../../src/data/constants'

// Module Federation smoke test: the matching board is rendered by the
// team_allocation_component REMOTE, loaded by the core shell from
// /team-allocation/remoteEntry.js through the e2e nginx proxy. If the remote
// fails to load, the shell renders a LoadingError instead of the heading. The
// old /allocations link redirects to /matching.
test.use({ role: 'course-lecturer' })

test.describe('team allocation: module federation smoke', () => {
  test('the remote loads and renders inside the core shell', async ({ page }) => {
    const matching = new TeamMatchingPage(page)
    await page.goto(
      `/management/course/${SEEDED_COURSES.fullCourse.id}/${FULL_COURSE_PHASES.teamAllocation.id}/allocations`,
    )
    await expect(page).toHaveURL(/\/matching$/)
    await matching.expectLoaded()
  })
})
