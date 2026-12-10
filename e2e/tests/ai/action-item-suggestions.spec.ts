import { apiContextFor } from '../../src/fixtures/api'
import { expect, test } from '../../src/fixtures/auth'
import { ASSESSMENT_FIXTURE_PHASES, SEEDED_COURSES } from '../../src/data/constants'
import { ASSESSMENT_API, BASE_URL } from '../../src/env'
import { AssessmentPage } from '../../src/pages/AssessmentPage'
import { aiUrl, setAssessmentPhaseKey } from './helpers'

const COURSE = SEEDED_COURSES.fullCourse.id
const PHASE = ASSESSMENT_FIXTURE_PHASES.aiSuggestions
// Seeded in seed/assessment.sql: Stan's assessment is complete, Selma's is not.
const STAN = 'a0000001-0000-0000-0000-000000000001'
const SELMA = 'ca000008-0000-4000-8000-000000000008'
const EDITED_ACTION = 'Attend every standup and share your updates there'
const PHASE_API = `${BASE_URL}${ASSESSMENT_API}/course_phase/${PHASE}`
const ACTION_ITEMS_URL = `${PHASE_API}/student-assessment/action-item/course-participation/${STAN}`

interface RecordedEvent {
  type: string
  data: { editDistance?: number }
}

test.describe('AI action item suggestion panel', () => {
  test.use({ role: 'course-lecturer' })
  test.beforeAll(() => setAssessmentPhaseKey(PHASE))

  test('turns a suggestion into an action item and records every decision', async ({ page }) => {
    await new AssessmentPage(page).goto(COURSE, PHASE, `/participants/${STAN}`)
    const panel = page.getByRole('region', { name: 'AI action item suggestions' })
    await expect(panel.getByText('AI-generated')).toBeVisible({ timeout: 15_000 })

    const streamed = page.waitForResponse((res) =>
      res.url().includes('/ai/action-item-suggestions/'),
    )
    await panel.getByRole('button', { name: 'Suggest Action Items' }).click()
    const callId = (await streamed).headers()['x-prompt-ai-call-id']
    expect(callId).toBeTruthy()

    const drafts = panel.getByRole('textbox', { name: 'Suggested action item' })
    await expect(drafts).toHaveCount(2)
    await expect(drafts.nth(0)).toHaveValue(
      'Keep the backlog tidy for the team, as you did this semester',
    )
    await expect(drafts.nth(1)).toHaveValue('Attend every standup and share your own updates')

    // The citation shows the original feedback item, which the reviewer may read in full.
    await panel.getByText('F2', { exact: true }).hover()
    await expect(page.getByRole('tooltip')).toContainText('often skipped the standup')
    await page.mouse.move(0, 0)

    await drafts.nth(1).fill(EDITED_ACTION)
    await panel.getByRole('button', { name: 'Add as Action Item' }).nth(1).click()
    await expect(drafts).toHaveCount(1)
    await panel.getByRole('button', { name: 'Dismiss' }).click()
    await expect(panel.getByText('No suggestions left.')).toBeVisible()

    const lecturer = await apiContextFor('course-lecturer')
    const admin = await apiContextFor('admin')
    try {
      const actionItems = await (await lecturer.get(ACTION_ITEMS_URL)).json()
      expect((actionItems as { action: string }[]).map((item) => item.action)).toContain(
        EDITED_ACTION,
      )

      await expect
        .poll(async () => {
          const call = await (await admin.get(aiUrl(PHASE, `calls/${callId}`))).json()
          // Every read of the call by an admin adds a content_viewed event of its own.
          return (call.events as RecordedEvent[])
            .map((event) => event.type)
            .filter((type) => type !== 'content_viewed')
        })
        .toEqual(['shown', 'edited', 'rejected'])
      const call = await (await admin.get(aiUrl(PHASE, `calls/${callId}`))).json()
      const edited = (call.events as RecordedEvent[]).find((event) => event.type === 'edited')
      expect(edited?.data.editDistance).toBeGreaterThan(0)
    } finally {
      await lecturer.dispose()
      await admin.dispose()
    }
  })

  test('is not offered before the assessment is complete', async ({ page }) => {
    await new AssessmentPage(page).goto(COURSE, PHASE, `/participants/${SELMA}`)

    await expect(page.getByText('Action Items', { exact: true })).toBeVisible({ timeout: 15_000 })
    await expect(page.getByRole('region', { name: 'AI action item suggestions' })).toHaveCount(0)
  })
})
