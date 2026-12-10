import { SEEDED_COURSES, TEAM_ALLOCATION_PHASES } from '../../src/data/constants'
import { expect, test } from '../../src/fixtures/auth'
import { TeamAllocationPage } from '../../src/pages/TeamAllocationPage'
import { TeamMatchingPage } from '../../src/pages/TeamMatchingPage'
import {
  asLecturer,
  createTeam,
  getMatchingConfig,
  type MatchingConfigInput,
  resetMatching,
  updateMatchingConfig,
} from './helpers'

const PHASE_ID = TEAM_ALLOCATION_PHASES.variants
const COURSE_ID = SEEDED_COURSES.fullCourse.id
const TEAMS = ['E2E Variants Alpha', 'E2E Variants Beta']

// The opposite of the first variant, so each of its controls has something to save.
const START: Partial<MatchingConfigInput> = {
  surveyEnabled: false,
  preferenceMode: 'none',
  topK: 3,
  skillsEnabled: false,
  preferenceWeight: 60,
  constraintWeight: 60,
  waitlistAllowed: false,
  seatPriority: 'lot',
  showWaitlistPosition: false,
  levelSource: 'none',
  cardAttributes: [],
  timeLimitSeconds: 2,
}

// A control on the settings page and its value. Some controls only show once an earlier one is
// set, so a variant lists them in page order.
type Control = ['switch', string, boolean] | ['select', string, string] | ['number', string, number]

interface Variant {
  name: string
  controls: Control[]
  saved: Partial<MatchingConfigInput>
}

// Each variant starts from the settings the previous one saved.
const VARIANTS: Variant[] = [
  {
    name: 'every team ranked, skills, waitlist with position, assessment levels',
    controls: [
      ['switch', 'Ask students', true],
      ['select', 'Team ranking', 'Rank every team'],
      ['switch', 'Skill self-assessment', true],
      ['number', 'Weight of student preferences', 0],
      ['number', 'Weight of soft constraints', 100],
      ['switch', 'Allow a waitlist', true],
      ['switch', 'Students see their waitlist position', true],
      ['select', 'Level source', 'Assessment of an earlier phase'],
      ['select', 'First card attribute', 'Gender'],
      ['select', 'Second card attribute', 'Nationality'],
      ['number', 'Time limit of a run', 1],
    ],
    saved: {
      surveyEnabled: true,
      preferenceMode: 'all',
      skillsEnabled: true,
      preferenceWeight: 0,
      constraintWeight: 100,
      waitlistAllowed: true,
      showWaitlistPosition: true,
      levelSource: 'assessment',
      cardAttributes: ['gender', 'nationality'],
      timeLimitSeconds: 1,
    },
  },
  {
    name: 'top teams ranked, no skills, waitlist without position, application levels',
    controls: [
      ['select', 'Team ranking', 'Rank the top teams'],
      ['number', 'Teams to rank', 1],
      ['switch', 'Skill self-assessment', false],
      ['number', 'Weight of student preferences', 100],
      ['number', 'Weight of soft constraints', 0],
      ['switch', 'Students see their waitlist position', false],
      ['select', 'Level source', 'Application score'],
    ],
    saved: {
      preferenceMode: 'top_k',
      topK: 1,
      skillsEnabled: false,
      preferenceWeight: 100,
      constraintWeight: 0,
      waitlistAllowed: true,
      showWaitlistPosition: false,
      levelSource: 'application',
    },
  },
  {
    name: 'no ranking, skills, no waitlist, no levels',
    controls: [
      ['select', 'Team ranking', 'No ranking'],
      ['switch', 'Skill self-assessment', true],
      ['switch', 'Allow a waitlist', false],
      ['select', 'Level source', 'None'],
    ],
    saved: {
      surveyEnabled: true,
      preferenceMode: 'none',
      skillsEnabled: true,
      waitlistAllowed: false,
      levelSource: 'none',
    },
  },
  {
    name: 'no survey',
    controls: [['switch', 'Ask students', false]],
    saved: { surveyEnabled: false },
  },
]

const savedConfig = (): Promise<MatchingConfigInput> =>
  asLecturer((api) => getMatchingConfig(api, PHASE_ID))

const set = (settings: TeamAllocationPage, control: Control) => {
  switch (control[0]) {
    case 'switch':
      return settings.setSwitch(control[1], control[2])
    case 'select':
      return settings.choose(control[1], control[2])
    case 'number':
      return settings.fill(control[1], String(control[2]))
  }
}

const expectShown = (settings: TeamAllocationPage, control: Control) => {
  switch (control[0]) {
    case 'switch':
      return settings.expectSwitch(control[1], control[2])
    case 'select':
      return settings.expectChosen(control[1], control[2])
    case 'number':
      return settings.expectFilled(control[1], String(control[2]))
  }
}

test.use({ role: 'course-lecturer' })

test.describe('team allocation: settings variants', () => {
  test.describe.configure({ mode: 'serial' })

  test.beforeAll(() =>
    asLecturer(async (api) => {
      await resetMatching(api, PHASE_ID, TEAMS)
      await updateMatchingConfig(api, PHASE_ID, START)
      for (const team of TEAMS) await createTeam(api, PHASE_ID, team)
    }),
  )

  for (const variant of VARIANTS) {
    test(`saves, keeps and matches with ${variant.name}`, async ({ page }) => {
      const settings = new TeamAllocationPage(page)
      await settings.goto(COURSE_ID, PHASE_ID, '/settings')
      await settings.expectSettingsLoaded()

      for (const control of variant.controls) await set(settings, control)
      await settings.expectSaved()
      await expect.poll(savedConfig, { timeout: 15_000 }).toMatchObject(variant.saved)

      await page.reload()
      await settings.expectSettingsLoaded()
      for (const control of variant.controls) await expectShown(settings, control)

      const matching = new TeamMatchingPage(page)
      await matching.goto(COURSE_ID, PHASE_ID)
      await matching.expectLoaded()
      await matching.distributeAndApply()
    })
  }

  test('keeps a changed setting in place while the missing settings above it change', async ({
    page,
  }) => {
    const settings = new TeamAllocationPage(page)
    await settings.goto(COURSE_ID, PHASE_ID, '/settings')
    await settings.expectSettingsLoaded()
    const toggle = page.getByRole('switch', { name: 'Ask students', exact: true })
    await toggle.evaluate((element) => element.scrollIntoView({ block: 'center' }))
    const before = await toggle.boundingBox()

    // Without a survey timeframe, turning the survey on adds it to the missing settings
    await settings.setSwitch('Ask students', true)
    await settings.expectSaved()
    await expect(page.getByText('Missing: Survey Timeframe')).toBeVisible()
    expect((await toggle.boundingBox())?.y).toBeCloseTo(before?.y ?? Number.NaN, 0)
  })
})
