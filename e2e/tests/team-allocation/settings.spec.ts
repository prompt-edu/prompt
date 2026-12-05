import { SEEDED_COURSES, TEAM_ALLOCATION_PHASES } from '../../src/data/constants'
import { expect, test } from '../../src/fixtures/auth'
import { TeamAllocationPage } from '../../src/pages/TeamAllocationPage'
import {
  asLecturer,
  deleteTeamsByName,
  getMatchingConfig,
  type MatchingConfigInput,
  updateMatchingConfig,
} from './helpers'

const PHASE_ID = TEAM_ALLOCATION_PHASES.setup
const COURSE_ID = SEEDED_COURSES.fullCourse.id
const ALPHA = 'E2E Settings Alpha'
const BETA = 'E2E Settings Beta'

const savedConfig = (): Promise<MatchingConfigInput> =>
  asLecturer((api) => getMatchingConfig(api, PHASE_ID))

test.use({ role: 'course-lecturer' })

test.describe('team allocation: settings', () => {
  test.beforeAll(() =>
    asLecturer(async (api) => {
      await deleteTeamsByName(api, PHASE_ID, [ALPHA, BETA])
      await updateMatchingConfig(api, PHASE_ID, {
        surveyEnabled: true,
        preferenceMode: 'all',
        skillsEnabled: true,
        waitlistAllowed: false,
        seatPriority: 'lot',
      })
    }),
  )

  test.afterAll(() => asLecturer((api) => deleteTeamsByName(api, PHASE_ID, [ALPHA, BETA])))

  test('configures the survey and the waitlist, saving each change on its own', async ({
    page,
  }) => {
    const settings = new TeamAllocationPage(page)
    await settings.goto(COURSE_ID, PHASE_ID, '/settings')
    await settings.expectSettingsLoaded()

    await settings.choose('Team ranking', 'Rank the top teams')
    await settings.fill('Teams to rank', '2')
    await settings.setSwitch('Skill self-assessment', false)
    await settings.expectSaved()
    await expect.poll(savedConfig, { timeout: 15_000 }).toMatchObject({
      surveyEnabled: true,
      preferenceMode: 'top_k',
      topK: 2,
      skillsEnabled: false,
    })

    // An invalid value is not saved, the status says why
    await settings.fill('Teams to rank', '0')
    await expect(page.getByRole('status')).toContainText('Not saved')
    await settings.fill('Teams to rank', '3')
    await expect.poll(async () => (await savedConfig()).topK, { timeout: 15_000 }).toBe(3)

    await settings.choose('Team ranking', 'Rank every team')
    await expect
      .poll(async () => (await savedConfig()).preferenceMode, { timeout: 15_000 })
      .toBe('all')

    await settings.setSwitch('Ask students', false)
    await expect(page.getByRole('combobox', { name: 'Team ranking' })).toBeHidden()
    await settings.setSwitch('Allow a waitlist', true)
    await settings.choose('Who gets a seat first', 'By level')
    await expect
      .poll(savedConfig, { timeout: 15_000 })
      .toMatchObject({ surveyEnabled: false, waitlistAllowed: true, seatPriority: 'level' })

    await settings.choose('Who gets a seat first', 'By lot')
    await expect
      .poll(async () => (await savedConfig()).seatPriority, { timeout: 15_000 })
      .toBe('lot')
  })

  test('lists the projects first', async ({ page }) => {
    const settings = new TeamAllocationPage(page)
    await settings.goto(COURSE_ID, PHASE_ID, '/settings')
    await settings.expectSettingsLoaded()

    const top = async (title: string) =>
      (await page.getByText(title, { exact: true }).first().boundingBox())?.y ?? 0
    expect(await top('Projects')).toBeLessThan(await top('Survey and Skills'))
  })

  test('adds a project with a description, then a size and a constraint', async ({ page }) => {
    const settings = new TeamAllocationPage(page)
    await settings.goto(COURSE_ID, PHASE_ID, '/settings')
    await settings.expectSettingsLoaded()

    await settings.addProject(ALPHA, {
      description: 'Alpha builds a robot.',
      minSize: 2,
      maxSize: 4,
    })
    await expect(settings.projectRow(ALPHA)).toContainText('Alpha builds a robot.')
    await expect(settings.projectRow(ALPHA)).toContainText('2-4')

    // Selma is the phase's only female participant.
    await settings.addConstraint(ALPHA, 'Gender', 'Female (1)', 1)
    await expect(settings.projectRow(ALPHA)).toContainText('Gender is Female: min 1')
  })

  test('imports projects from a CSV only after a clean dry run', async ({ page }) => {
    const settings = new TeamAllocationPage(page)
    await settings.goto(COURSE_ID, PHASE_ID, '/settings')
    await settings.expectSettingsLoaded()
    await settings.openCsvImport()
    const dialog = settings.csvDialog()

    await settings.checkCsv(`name,minSize,maxSize\n${BETA},3,2`)
    await expect(dialog.getByText('The file has 1 errors')).toBeVisible()
    await expect(dialog.getByText(/^Line 2: /)).toBeVisible()
    await expect(dialog.getByRole('button', { name: 'Import', exact: true })).toHaveCount(0)

    await settings.checkCsv(`name,minSize,maxSize,gender=female\n${BETA},1,3,1-`)
    await expect(dialog.getByText('Ready to import')).toBeVisible()
    await expect(dialog).toContainText(
      '1 projects will be created and 0 updated, with 1 constraints.',
    )
    await dialog.getByRole('button', { name: 'Import', exact: true }).click()
    await expect(dialog).toBeHidden({ timeout: 15_000 })
    await expect(page.getByText('Projects imported', { exact: true })).toBeVisible()

    await expect(settings.projectRow(BETA)).toContainText('1-3')
    await expect(settings.projectRow(BETA)).toContainText('Gender is Female: min 1')
  })
})
