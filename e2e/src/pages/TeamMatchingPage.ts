import { expect, type Locator, type Page } from '@playwright/test'

// /management/course/:courseId/:phaseId/matching - the Team Allocation matching
// board: one column per project, the pool and the waitlist in the bottom panel,
// and the dialogs for runs, constraints, saving and publishing.
export class TeamMatchingPage {
  constructor(private readonly page: Page) {}

  async goto(courseId: string, phaseId: string) {
    await this.page.goto(`/management/course/${courseId}/${phaseId}/matching`)
  }

  async expectLoaded() {
    await expect(
      this.page.getByRole('heading', { level: 1, name: 'Team Matching', exact: true }),
    ).toBeVisible({ timeout: 15_000 })
  }

  column(team: string): Locator {
    return this.page.getByRole('region', { name: team, exact: true })
  }

  bottomPanel(): Locator {
    return this.page.getByRole('region', { name: 'Students, waitlist and statistics' })
  }

  card(student: string, scope: Page | Locator = this.page): Locator {
    return scope.getByRole('button', { name: student, exact: true })
  }

  async showTab(tab: 'Students' | 'Waitlist') {
    await this.bottomPanel()
      .getByRole('tab', { name: new RegExp(`^${tab}`) })
      .click()
  }

  // Moves with the keyboard: "m" on a focused card opens the move dialog.
  async moveWithKeyboard(student: string, team: string) {
    await this.card(student).focus()
    await this.page.keyboard.press('m')
    const dialog = this.page.getByRole('dialog', { name: `Move ${student}` })
    await dialog.getByPlaceholder(`Move ${student} to...`).fill(team)
    await this.page.keyboard.press('Enter')
    await expect(dialog).toBeHidden()
  }

  async cardAction(student: string, action: string) {
    await this.page.getByRole('button', { name: `Actions for ${student}` }).click()
    await this.page.getByRole('menuitem', { name: action, exact: true }).click()
  }

  async moveWithMenu(student: string, target: string) {
    await this.cardAction(student, 'Move to...')
    const dialog = this.page.getByRole('dialog', { name: `Move ${student}` })
    // A suggested project shows up a second time under "All projects", which comes last.
    await dialog.getByRole('option', { name: target, exact: true }).last().click()
    await expect(dialog).toBeHidden()
  }

  constraintSummary(): Locator {
    return this.page.getByRole('dialog', { name: 'Constraint Summary' })
  }

  async openConstraintSummary() {
    await this.page.getByRole('button', { name: 'Constraints', exact: true }).click()
    await expect(this.constraintSummary()).toBeVisible()
  }

  // Starts a run from the constraint summary, waits for the proposal and applies it.
  async distributeAndApply() {
    // After a settings change a banner offers the same button below the header.
    await this.page.getByRole('button', { name: 'Distribute Teams' }).first().click()
    await this.constraintSummary().getByRole('button', { name: 'Distribute Teams' }).click()
    const proposal = this.page.getByRole('dialog', { name: 'Proposal' })
    await expect(proposal).toBeVisible({ timeout: 60_000 })
    await expect(proposal.getByRole('columnheader', { name: 'Proposal' })).toBeVisible()
    await proposal.getByRole('button', { name: 'Apply proposal' }).click()
    const applied = this.page.getByRole('dialog', { name: 'Proposal applied' })
    await expect(applied).toBeVisible({ timeout: 15_000 })
    await applied.getByRole('button', { name: 'Close' }).first().click()
    await expect(applied).toBeHidden()
  }

  async save() {
    await this.page.getByRole('button', { name: 'Save', exact: true }).click()
    const dialog = this.page.getByRole('dialog', { name: 'Save the draft' })
    await dialog.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(dialog).toBeHidden({ timeout: 15_000 })
    await expect(
      this.page.getByText('Saved. Later phases and tutors see the teams, students do not.', {
        exact: true,
      }),
    ).toBeVisible()
  }

  publishDialog(): Locator {
    return this.page.getByRole('dialog', { name: /^Publish (changes )?to students$/ })
  }

  async openPublish() {
    await this.page.getByRole('button', { name: 'Publish', exact: true }).click()
    await expect(this.publishDialog()).toBeVisible()
  }

  // Publishes from the open publish dialog, saving first when the draft has unsaved changes.
  async publish() {
    const dialog = this.publishDialog()
    await expect(dialog.getByRole('switch', { name: /Send emails/ })).toHaveAttribute(
      'aria-checked',
      'true',
    )
    const saveFirst = dialog.getByRole('button', { name: 'Save changes' })
    if (await saveFirst.isVisible()) await saveFirst.click()
    await dialog.getByRole('button', { name: 'Publish', exact: true }).click()
    await expect(dialog).toBeHidden({ timeout: 30_000 })
    // The toast text, not its screen reader announcement.
    await expect(this.page.getByText(/^\d+ emails? sent/)).toBeVisible()
  }

  async closeWaitlist() {
    await this.publishDialog().getByRole('button', { name: 'Close waitlist...' }).click()
    const confirm = this.page.getByRole('alertdialog', { name: 'Close the waitlist?' })
    await confirm.getByRole('button', { name: 'Close waitlist' }).click()
    await expect(confirm).toBeHidden()
    await expect(this.page.getByText(/^Waitlist closed\./)).toBeVisible({ timeout: 15_000 })
  }
}
