import type { Workspace } from '../../../interfaces/matching'
import { plural } from '../../../utils/plural'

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

/** Constraints or setup changed after the last run started. */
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
