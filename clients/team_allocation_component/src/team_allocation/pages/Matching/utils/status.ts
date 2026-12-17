import type { Workspace } from '../../../interfaces/matching'
import { plural } from '../../../utils/plural'

const AMBER = 'border-transparent bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300'

// Badge colors of the matching pages. Soft and hard are the states of a constraint.
export const TONE_CLASS = {
  ok: 'border-transparent bg-green-100 text-green-700 dark:bg-green-950 dark:text-green-300',
  info: 'border-transparent bg-blue-100 text-blue-700 dark:bg-blue-950 dark:text-blue-300',
  neutral: '',
  warning: AMBER,
  soft: AMBER,
  hard: 'border-transparent bg-red-100 text-red-700 dark:bg-red-950 dark:text-red-300',
}

export interface StateBadge {
  label: string
  tone: 'info' | 'neutral' | 'warning' | 'ok'
  title: string
}

/** Draft, saved or published, as the action bar shows it. */
export const workspaceState = (
  workspace: Pick<
    Workspace,
    'version' | 'savedVersion' | 'published' | 'unsavedChanges' | 'unpublishedChanges'
  >,
): StateBadge => {
  if (workspace.unsavedChanges > 0) {
    return {
      label: `Draft - ${plural(workspace.unsavedChanges, 'change')} not saved`,
      tone: 'info',
      title: 'Changes are stored live for all editors, but not yet in the allocation.',
    }
  }
  if (workspace.savedVersion === null) {
    return {
      label: 'Draft - not saved yet',
      tone: 'info',
      title: 'Later phases and tutors see the teams after the first save.',
    }
  }
  if (!workspace.published) {
    return {
      label: 'Saved - not published',
      tone: 'neutral',
      title: 'Later phases and tutors see the teams, students do not.',
    }
  }
  if (workspace.unpublishedChanges > 0) {
    return {
      label: `Published - ${plural(workspace.unpublishedChanges, 'student')} changed`,
      tone: 'warning',
      title:
        'Students still see the last published state. Publish again to tell the students who changed.',
    }
  }
  return { label: 'Published', tone: 'ok', title: 'Students see their team.' }
}

/** Constraints or settings changed after the last run started. */
export const constraintsChangedSinceRun = (
  workspace: Pick<Workspace, 'constraintsChangedAt' | 'lastRunAt'>,
): boolean =>
  !!workspace.constraintsChangedAt &&
  !!workspace.lastRunAt &&
  Date.parse(workspace.constraintsChangedAt) > Date.parse(workspace.lastRunAt)

/**
 * The publish dialog opens once something is saved or changed: besides publishing changes it resends
 * failed emails and closes the waitlist, so it stays reachable after a publish.
 */
export const canPublish = (
  workspace: Pick<Workspace, 'savedVersion' | 'unsavedChanges'>,
): boolean => workspace.unsavedChanges > 0 || workspace.savedVersion !== null

/** A publish would neither change what students see nor send an email. */
export const nothingToPublish = (
  workspace: Pick<Workspace, 'published' | 'unpublishedChanges'>,
  mails: number,
  sendMail: boolean,
): boolean =>
  workspace.published && workspace.unpublishedChanges === 0 && (!sendMail || mails === 0)
