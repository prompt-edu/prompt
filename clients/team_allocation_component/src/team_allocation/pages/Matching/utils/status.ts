import type { Workspace } from '../../../interfaces/matching'

export interface StateBadge {
  label: string
  tone: 'info' | 'neutral' | 'warning' | 'ok'
  title: string
}

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`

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

/** Publish makes sense: something saved is not published yet, or there are unsaved changes. */
export const canPublish = (
  workspace: Pick<
    Workspace,
    'savedVersion' | 'published' | 'unsavedChanges' | 'unpublishedChanges'
  >,
): boolean =>
  workspace.unsavedChanges > 0 ||
  (workspace.savedVersion !== null && (!workspace.published || workspace.unpublishedChanges > 0))
