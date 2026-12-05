import { SEEDED_COURSES, TEAM_ALLOCATION_PHASES } from '../../src/data/constants'
import { expect, test } from '../../src/fixtures/auth'
import { TeamAllocationPage } from '../../src/pages/TeamAllocationPage'
import {
  asLecturer,
  deleteTeamsByName,
  deleteValueListsByName,
  getMatchingConfig,
  type MatchingConfigInput,
  updateMatchingConfig,
} from './helpers'

const PHASE_ID = TEAM_ALLOCATION_PHASES.setup
const COURSE_ID = SEEDED_COURSES.fullCourse.id
const ALPHA = 'E2E Settings Alpha'
const BETA = 'E2E Settings Beta'
const GAMMA = 'E2E Settings Gamma'
const DELTA = 'E2E Settings Delta'
const PROJECTS = [ALPHA, BETA, GAMMA, DELTA]
const COUNTRY_LIST = 'E2E Embargo'

const savedConfig = (): Promise<MatchingConfigInput> =>
  asLecturer((api) => getMatchingConfig(api, PHASE_ID))

test.use({ role: 'course-lecturer' })

test.describe('team allocation: settings', () => {
  test.beforeAll(() =>
    asLecturer(async (api) => {
      await deleteTeamsByName(api, PHASE_ID, PROJECTS)
      await deleteValueListsByName(api, PHASE_ID, [COUNTRY_LIST])
      await updateMatchingConfig(api, PHASE_ID, {
        surveyEnabled: true,
        preferenceMode: 'all',
        skillsEnabled: true,
        waitlistAllowed: false,
        seatPriority: 'lot',
      })
    }),
  )

  test.afterAll(() =>
    asLecturer(async (api) => {
      // Deleting a project deletes its constraints, so the list is no longer in use
      await deleteTeamsByName(api, PHASE_ID, PROJECTS)
      await deleteValueListsByName(api, PHASE_ID, [COUNTRY_LIST])
    }),
  )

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

    // Cmd+Enter in the description adds the project
    await settings.addProject(ALPHA, {
      description: 'Alpha builds a robot.',
      minSize: 2,
      maxSize: 4,
      submitWithKeyboard: true,
    })
    await expect(settings.projectRow(ALPHA)).toContainText('Alpha builds a robot.')
    await expect(settings.projectRow(ALPHA)).toContainText('2-4')

    // Selma is the phase's only female participant.
    await settings.addConstraint(ALPHA, 'Gender', 'Female (1)', 1)
    await expect(settings.projectRow(ALPHA)).toContainText('Gender is Female: min 1')
  })

  test('imports projects from a CSV only after a clean check', async ({ page }) => {
    const settings = new TeamAllocationPage(page)
    await settings.goto(COURSE_ID, PHASE_ID, '/settings')
    await settings.expectSettingsLoaded()
    await settings.openCsvImport()
    const dialog = settings.csvDialog()
    const importButton = dialog.getByRole('button', { name: 'Import', exact: true })

    await settings.uploadCsv(`name,min_size,max_size,study_program\n${BETA},3,2,Physics`)
    await expect(dialog.getByText('The file has 2 errors')).toBeVisible()
    await expect(dialog.getByText(/^Line 2: min_size must be/)).toBeVisible()
    // The message lists the programs of the central list
    await expect(dialog.getByText(/^Line 2: column study_program: "Physics"/)).toContainText(
      'Computer Science',
    )
    await expect(importButton).toBeDisabled()

    await settings.uploadCsv(
      'name,description,min_size,max_size,gender,gender count,~study_program\n' +
        `${BETA},"Beta builds a drone.\nWith a camera.",1,3,female,1+,"CS, Information Systems"`,
    )
    await expect(dialog.getByText('Ready to import')).toBeVisible()
    await expect(dialog).toContainText(
      '1 projects will be created and 0 updated, with 2 constraints.',
    )
    const preview = settings.csvPreviewProject(BETA)
    await expect(preview).toContainText('New')
    await expect(preview).toContainText('Gender is Female: min 1')
    await expect(preview).toContainText(
      'Study program is one of Computer Science, Information Systems: min 1 (soft)',
    )
    await importButton.click()
    await expect(dialog).toBeHidden({ timeout: 15_000 })
    await expect(page.getByText('Projects imported', { exact: true })).toBeVisible()

    await expect(settings.projectRow(BETA)).toContainText('Beta builds a drone.')
    await expect(settings.projectRow(BETA)).toContainText('1-3')
    await expect(settings.projectRow(BETA)).toContainText('Gender is Female: min 1')
  })

  test('imports projects with only names, then sets a country list from the file', async ({
    page,
  }) => {
    const settings = new TeamAllocationPage(page)
    await settings.goto(COURSE_ID, PHASE_ID, '/settings')
    await settings.expectSettingsLoaded()

    await settings.addCountryList(COUNTRY_LIST, ['Russia'])
    await expect(settings.countryListRow(COUNTRY_LIST)).toContainText('Russia')
    await expect(settings.countryListRow(COUNTRY_LIST)).toContainText('No project')

    await settings.openCsvImport()
    await settings.importCsv(`name\n${GAMMA}\n${DELTA}`)
    await expect(settings.projectRow(GAMMA)).toBeVisible()
    await expect(settings.projectRow(DELTA)).toBeVisible()

    await settings.openCsvImport()
    await settings.uploadCsv(`Name;Country List\n${GAMMA};${COUNTRY_LIST}`)
    const preview = settings.csvPreviewProject(GAMMA)
    await expect(preview).toContainText('Update')
    await expect(preview).toContainText(`Nationality is in list ${COUNTRY_LIST}: none`)
    await settings.csvDialog().getByRole('button', { name: 'Import', exact: true }).click()
    await expect(settings.csvDialog()).toBeHidden({ timeout: 15_000 })

    await expect(settings.projectRow(GAMMA)).toContainText(
      `Nationality is in list ${COUNTRY_LIST}: none`,
    )
    await expect(settings.countryListRow(COUNTRY_LIST)).toContainText(GAMMA)
  })
})
