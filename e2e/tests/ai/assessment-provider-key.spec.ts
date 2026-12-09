import type { APIRequestContext } from '@playwright/test'
import { apiContextFor } from '../../src/fixtures/api'
import { expect, test } from '../../src/fixtures/auth'
import {
  ASSESSMENT_FOREIGN_PHASE_ID,
  FULL_COURSE_PHASES,
  SEEDED_COURSES,
} from '../../src/data/constants'
import { ASSESSMENT_API, BASE_URL } from '../../src/env'
import { AssessmentPage } from '../../src/pages/AssessmentPage'
import type { Role } from '../../src/data/roles'

const COURSE = SEEDED_COURSES.fullCourse.id
const PHASE = FULL_COURSE_PHASES.assessment.id
const keyUrl = (phaseId: string) =>
  `${BASE_URL}${ASSESSMENT_API}/course_phase/${phaseId}/ai/provider-key`
const KEY_URL = keyUrl(PHASE)
const CONFIG_URL = `${BASE_URL}${ASSESSMENT_API}/course_phase/${PHASE}/config`
const LOGOS_KEY = 'logos-e2e-settings-key-wxyz'
const REPLACED_KEY = 'logos-e2e-replaced-key-9876'

async function asRole<T>(role: Role, run: (api: APIRequestContext) => Promise<T>) {
  const api = await apiContextFor(role)
  try {
    return await run(api)
  } finally {
    await api.dispose()
  }
}

const removeKey = () =>
  asRole('admin', async (admin) => {
    expect((await admin.delete(KEY_URL)).status()).toBe(204)
  })

// Both tests change the key of the same phase, so they must not overlap.
test.describe.configure({ mode: 'serial' })

test.describe('Logos key of an assessment phase', () => {
  test.beforeAll(removeKey)
  test.afterAll(removeKey)

  test.describe('as a course lecturer', () => {
    test.use({ role: 'course-lecturer' })

    test('sets, replaces and removes the key in the settings', async ({ page }) => {
      const assessment = new AssessmentPage(page)
      await assessment.goto(COURSE, PHASE, '/settings')
      await assessment.expectSettingsLoaded()

      const card = page
        .locator('div.p-6')
        .filter({ has: page.getByRole('heading', { name: 'AI Features' }) })
      await expect(card.getByText('No Key', { exact: true })).toBeVisible()

      await card.getByLabel('Logos Key').fill(LOGOS_KEY)
      await card.getByRole('button', { name: 'Save Key' }).click()
      await expect(card.getByText('Key Configured', { exact: true })).toBeVisible()
      await expect(card.getByText('Logos key ending in wxyz')).toBeVisible()
      await expect(card.getByText(/Set by Lector Lector on/)).toBeVisible()
      expect(await page.content()).not.toContain(LOGOS_KEY)

      await card.getByRole('button', { name: 'Replace Key' }).click()
      await card.getByLabel('New Logos Key').fill(REPLACED_KEY)
      await card.getByRole('button', { name: 'Save Key' }).click()
      await expect(card.getByText('Logos key ending in 9876')).toBeVisible()

      await card.getByRole('button', { name: 'Remove Key' }).click()
      const dialog = page.getByRole('alertdialog')
      await expect(dialog.getByText('Remove the Logos Key?')).toBeVisible()
      await dialog.getByRole('button', { name: 'Remove Key' }).click()
      await expect(card.getByText('No Key', { exact: true })).toBeVisible()
      await expect(card.getByLabel('Logos Key')).toBeVisible()
    })
  })

  test('the API is write-only and limited to course lecturers and admins', async () => {
    await asRole('course-lecturer', async (lecturer) => {
      const set = await lecturer.put(KEY_URL, { data: { key: LOGOS_KEY } })
      expect(set.status()).toBe(200)
      expect(await set.text()).not.toContain(LOGOS_KEY)

      const status = await lecturer.get(KEY_URL)
      expect(status.status()).toBe(200)
      const body = await status.text()
      expect(body).not.toContain(LOGOS_KEY)
      expect(JSON.parse(body)).toMatchObject({ configured: true, keySuffix: 'wxyz' })

      const config = await (await lecturer.get(CONFIG_URL)).json()
      expect(config).toMatchObject({ aiEnabled: true, aiProviderKeyConfigured: true })
    })

    // `lecturer` holds PROMPT_Lecturer and lectures iPraktikumFull, so it is checked on a phase of
    // another course, where PROMPT_Lecturer alone is all it has.
    const refused = [
      { role: 'course-editor', url: KEY_URL },
      { role: 'student', url: KEY_URL },
      { role: 'lecturer', url: keyUrl(ASSESSMENT_FOREIGN_PHASE_ID) },
    ] as const
    for (const { role, url } of refused) {
      await asRole(role, async (api) => {
        expect((await api.get(url)).status(), `${role} reads`).toBe(403)
        const set = await api.put(url, { data: { key: REPLACED_KEY } })
        expect(set.status(), `${role} sets`).toBe(403)
        expect((await api.delete(url)).status(), `${role} removes`).toBe(403)
      })
    }

    await asRole('admin', async (admin) => {
      expect(await (await admin.get(KEY_URL)).json()).toMatchObject({ keySuffix: 'wxyz' })
    })
  })
})
