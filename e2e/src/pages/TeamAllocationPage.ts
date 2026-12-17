import { expect, type Locator, type Page } from '@playwright/test'

// /management/course/:courseId/:phaseId - the Team Allocation remote (Module
// Federation) rendered inside the core shell. Students land on the survey and
// their placement; staff get Participants, Settings and the matching board (see
// TeamMatchingPage).
export class TeamAllocationPage {
  constructor(private readonly page: Page) {}

  async goto(courseId: string, phaseId: string, subpath = '') {
    await this.page.goto(`/management/course/${courseId}/${phaseId}${subpath}`)
  }

  // Student page

  async expectStudentPageLoaded() {
    await expect(
      this.page.getByRole('heading', { level: 1, name: 'Team Allocation', exact: true }),
    ).toBeVisible({ timeout: 15_000 })
  }

  teamPreferences(): Locator {
    return this.page.locator('[data-rfd-droppable-id="teamRanking"]')
  }

  // The rank badges of the team list in order: a number for every ranked team, "-" for the rest.
  async expectRankBadges(badges: string[]) {
    const rows = this.teamPreferences().locator('[data-rfd-draggable-id]')
    await expect(rows).toHaveCount(badges.length, { timeout: 15_000 })
    for (const [index, badge] of badges.entries()) {
      await expect(rows.nth(index).getByText(badge, { exact: true })).toBeVisible()
    }
  }

  // The teams start shuffled and the ranking only counts once the student moved a
  // team, so this moves the first one down with the keyboard.
  async moveFirstTeamDown() {
    await this.teamPreferences().getByRole('button').first().focus()
    await this.page.keyboard.press('Space')
    await this.page.keyboard.press('ArrowDown')
    await this.page.keyboard.press('Space')
    await expect(this.page.getByText(/^The teams start in a random order\./)).toBeHidden()
  }

  async submitSurvey() {
    await this.page.getByRole('button', { name: 'Submit Survey Response' }).click()
    await expect(this.page.getByRole('heading', { name: 'Success' })).toBeVisible({
      timeout: 15_000,
    })
  }

  async expectNothingToDo() {
    await expect(this.page.getByText('Nothing to do for now', { exact: true })).toBeVisible({
      timeout: 15_000,
    })
    await expect(this.page.getByText('Team Preferences')).toHaveCount(0)
  }

  async expectTeamPlacement(teamName: string, memberNames: string[]) {
    await expect(this.page.getByText(`Your team: ${teamName}`, { exact: true })).toBeVisible({
      timeout: 15_000,
    })
    // The shell shows the user's own name too, so look only at the member list items.
    for (const name of memberNames) {
      await expect(this.page.getByRole('listitem').filter({ hasText: name })).toBeVisible()
    }
  }

  async expectWaitlistPlacement(position: number, total: number) {
    await expect(this.page.getByText('You are on the waitlist', { exact: true })).toBeVisible({
      timeout: 15_000,
    })
    await expect(this.page.getByText(`Position ${position} of ${total}.`)).toBeVisible()
  }

  // Settings page

  async expectSettingsLoaded() {
    await expect(
      this.page.getByRole('heading', { level: 1, name: 'Settings', exact: true }),
    ).toBeVisible({ timeout: 15_000 })
    await expect(this.page.getByRole('switch', { name: 'Allow a waitlist' })).toBeVisible({
      timeout: 15_000,
    })
  }

  async fill(label: string, value: string) {
    await this.page.getByLabel(label, { exact: true }).fill(value)
  }

  async setSwitch(label: string, on: boolean) {
    const toggle = this.page.getByRole('switch', { name: label, exact: true })
    if ((await toggle.getAttribute('aria-checked')) !== String(on)) await toggle.click()
    await expect(toggle).toHaveAttribute('aria-checked', String(on))
  }

  async choose(label: string, option: string) {
    await this.page.getByRole('combobox', { name: label, exact: true }).click()
    // By keyboard, as the refetch after an autosave can push the open list out of the viewport
    await this.page.getByRole('option', { name: option, exact: true }).focus()
    await this.page.keyboard.press('Enter')
    await this.expectChosen(label, option)
  }

  async expectSwitch(label: string, on: boolean) {
    await expect(this.page.getByRole('switch', { name: label, exact: true })).toHaveAttribute(
      'aria-checked',
      String(on),
    )
  }

  async expectChosen(label: string, option: string) {
    await expect(this.page.getByRole('combobox', { name: label, exact: true })).toHaveText(option)
  }

  async expectFilled(label: string, value: string) {
    await expect(this.page.getByLabel(label, { exact: true })).toHaveValue(value)
  }

  // The settings save on their own a moment after each change
  async expectSaved() {
    await expect(
      this.page.getByRole('status').filter({ hasText: 'All changes saved' }),
    ).toBeVisible({
      timeout: 15_000,
    })
  }

  // Only a project row has this button, a country list row may name the project too
  projectRow(name: string): Locator {
    return this.page.getByRole('row').filter({
      has: this.page.getByRole('button', { name: `Add a constraint to ${name}`, exact: true }),
    })
  }

  // The header button once there are projects, the start tile before
  addProjectButton(): Locator {
    return this.page.getByRole('button', { name: /^Add (a )?project/ })
  }

  // Adding asks for the name and description only, the sizes follow in Edit project.
  async addProject(
    name: string,
    {
      description,
      minSize,
      maxSize,
      submitWithKeyboard,
    }: {
      description?: string
      minSize?: number
      maxSize?: number
      submitWithKeyboard?: boolean
    } = {},
  ) {
    await this.addProjectButton().click()
    const dialog = this.page.getByRole('dialog', { name: 'Add project' })
    await expect(dialog.getByLabel('Minimum size')).toHaveCount(0)
    await dialog.getByLabel('Name', { exact: true }).fill(name)
    if (description) await dialog.getByLabel('Description').fill(description)
    if (submitWithKeyboard) await this.page.keyboard.press('ControlOrMeta+Enter')
    else await dialog.getByRole('button', { name: 'Add', exact: true }).click()
    await expect(dialog).toBeHidden({ timeout: 15_000 })
    if (minSize === undefined && maxSize === undefined) return

    await this.page.getByRole('button', { name: `Edit ${name}` }).click()
    const edit = this.page.getByRole('dialog', { name: 'Edit project' })
    if (minSize !== undefined) await edit.getByLabel('Minimum size').fill(String(minSize))
    if (maxSize !== undefined) await edit.getByLabel('Maximum size').fill(String(maxSize))
    await edit.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(edit).toBeHidden({ timeout: 15_000 })
  }

  // Adds a hard "attribute is value, at least min" constraint to one project.
  async addConstraint(project: string, attribute: string, value: string, min: number) {
    await this.page.getByRole('button', { name: `Add a constraint to ${project}` }).click()
    const dialog = this.page.getByRole('dialog', { name: 'Add constraint' })
    await dialog.getByRole('combobox', { name: 'Attribute' }).click()
    await this.page.getByRole('option', { name: attribute, exact: true }).click()
    await dialog.getByRole('combobox', { name: 'Value' }).click()
    await this.page.getByRole('option', { name: value, exact: true }).click()
    await dialog.getByLabel('At least').fill(String(min))
    await expect(dialog.getByRole('radio', { name: 'Hard' })).toHaveAttribute(
      'aria-checked',
      'true',
    )
    await dialog.getByRole('button', { name: 'Add', exact: true }).click()
    await expect(dialog).toBeHidden({ timeout: 15_000 })
  }

  csvDialog(): Locator {
    return this.page.getByRole('dialog', { name: 'Import projects from CSV' })
  }

  async openCsvImport() {
    await this.page.getByRole('button', { name: /^Import (from )?CSV/ }).click()
    await expect(this.csvDialog()).toBeVisible()
  }

  // Choosing a file checks it right away
  async uploadCsv(csv: string) {
    await this.csvDialog()
      .getByLabel('CSV file')
      .setInputFiles({ name: 'projects.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) })
  }

  async importCsv(csv: string) {
    const dialog = this.csvDialog()
    await this.uploadCsv(csv)
    await expect(dialog.getByText('Ready to import')).toBeVisible()
    await dialog.getByRole('button', { name: 'Import', exact: true }).click()
    await expect(dialog).toBeHidden({ timeout: 15_000 })
  }

  csvPreviewProject(name: string): Locator {
    return this.csvDialog()
      .getByRole('list', { name: 'Projects in the file' })
      .getByRole('listitem')
      .filter({ hasText: name })
  }

  countryListRow(name: string): Locator {
    return this.page
      .getByRole('row')
      .filter({ has: this.page.getByRole('cell', { name, exact: true }) })
  }

  async addCountryList(name: string, countries: string[]) {
    await this.page.getByRole('button', { name: 'Add list' }).click()
    const dialog = this.page.getByRole('dialog', { name: 'Add country list' })
    await dialog.getByLabel('Name').fill(name)
    await dialog.getByLabel('Countries').click()
    for (const country of countries) {
      await this.page.getByPlaceholder('Search...').fill(country)
      await this.page.getByRole('option', { name: country, exact: true }).click()
    }
    // Closes the country picker, not the dialog
    await this.page.keyboard.press('Escape')
    await dialog.getByRole('button', { name: 'Add', exact: true }).click()
    await expect(dialog).toBeHidden()
  }

  // Participants page

  async expectParticipantAllocatedTeam(lastName: string, teamName: string) {
    const table = this.page.locator('#table-view')
    await expect(
      table.getByRole('heading', { level: 1, name: 'Team Allocation Participants' }),
    ).toBeVisible({ timeout: 15_000 })
    const row = table.getByRole('row').filter({ hasText: lastName })
    await expect(row.getByText(teamName).first()).toBeVisible()
  }
}
