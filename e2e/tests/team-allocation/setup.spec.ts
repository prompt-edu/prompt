import { test, expect } from '../../src/fixtures/auth'
import { TeamAllocationPage } from '../../src/pages/TeamAllocationPage'
import { SEEDED_COURSES, TEAM_ALLOCATION_PHASES } from '../../src/data/constants'
import {
  asLecturer,
  deleteTeamsByName,
  getMatchingConfig,
  MatchingConfigInput,
  updateMatchingConfig,
} from './helpers'

const PHASE_ID = TEAM_ALLOCATION_PHASES.setup
const COURSE_ID = SEEDED_COURSES.fullCourse.id
const ALPHA = 'E2E Setup Alpha'
const BETA = 'E2E Setup Beta'

const savedConfig = (): Promise<MatchingConfigInput> =>
  asLecturer((api) => getMatchingConfig(api, PHASE_ID))

test.use({ role: 'course-lecturer' })

test.describe('team allocation: setup', () => {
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

  test('configures the survey and the waitlist', async ({ page }) => {
    const setup = new TeamAllocationPage(page)
    await setup.goto(COURSE_ID, PHASE_ID, '/setup')
    await setup.expectSetupLoaded()

    await setup.choose('Team ranking', 'Rank the top teams')
    await setup.fill('Teams to rank', '2')
    await setup.setSwitch('Skill self-assessment', false)
    await setup.saveSetup()
    expect(await savedConfig()).toMatchObject({
      surveyEnabled: true,
      preferenceMode: 'top_k',
      topK: 2,
      skillsEnabled: false,
    })

    await setup.choose('Team ranking', 'Rank every team')
    await setup.saveSetup()
    expect((await savedConfig()).preferenceMode).toBe('all')

    await setup.setSwitch('Ask students', false)
    await expect(page.getByRole('combobox', { name: 'Team ranking' })).toBeHidden()
    await setup.setSwitch('Allow a waitlist', true)
    await setup.choose('Who gets a seat first', 'By level')
    await setup.saveSetup()
    expect(await savedConfig()).toMatchObject({
      surveyEnabled: false,
      waitlistAllowed: true,
      seatPriority: 'level',
    })

    await setup.choose('Who gets a seat first', 'By lot')
    await setup.saveSetup()
    expect((await savedConfig()).seatPriority).toBe('lot')
  })

  test('adds a project with a size and a constraint', async ({ page }) => {
    const setup = new TeamAllocationPage(page)
    await setup.goto(COURSE_ID, PHASE_ID, '/setup')
    await setup.expectSetupLoaded()

    await setup.addProject(ALPHA, 2, 4)
    await expect(setup.projectRow(ALPHA)).toContainText('2-4')

    // Selma is the phase's only female participant.
    await setup.addConstraint(ALPHA, 'Gender', 'Female (1)', 1)
    await expect(setup.projectRow(ALPHA)).toContainText('Gender is Female: min 1')
  })

  test('imports projects from a CSV only after a clean dry run', async ({ page }) => {
    const setup = new TeamAllocationPage(page)
    await setup.goto(COURSE_ID, PHASE_ID, '/setup')
    await setup.expectSetupLoaded()
    await setup.openCsvImport()
    const dialog = setup.csvDialog()

    await setup.checkCsv(`name,minSize,maxSize\n${BETA},3,2`)
    await expect(dialog.getByText('The file has 1 errors')).toBeVisible()
    await expect(dialog.getByText(/^Line 2: /)).toBeVisible()
    await expect(dialog.getByRole('button', { name: 'Import', exact: true })).toHaveCount(0)

    await setup.checkCsv(`name,minSize,maxSize,gender=female\n${BETA},1,3,1-`)
    await expect(dialog.getByText('Ready to import')).toBeVisible()
    await expect(dialog).toContainText(
      '1 projects will be created and 0 updated, with 1 constraints.',
    )
    await dialog.getByRole('button', { name: 'Import', exact: true }).click()
    await expect(dialog).toBeHidden({ timeout: 15_000 })
    await expect(page.getByText('Projects imported', { exact: true })).toBeVisible()

    await expect(setup.projectRow(BETA)).toContainText('1-3')
    await expect(setup.projectRow(BETA)).toContainText('Gender is Female: min 1')
  })
})
