import { describe, expect, it } from 'vitest'
import { canPublish, constraintsChangedSinceRun, nothingToPublish, workspaceState } from './status'

const base = {
  version: 4,
  savedVersion: 4,
  published: false,
  unsavedChanges: 0,
  unpublishedChanges: 0,
}

describe('workspaceState', () => {
  it('walks from draft over saved to published', () => {
    expect(workspaceState({ ...base, unsavedChanges: 3 }).label).toBe('Draft - 3 changes not saved')
    expect(workspaceState({ ...base, savedVersion: null }).label).toBe('Draft - not saved yet')
    expect(workspaceState(base).label).toBe('Saved - not published')
    expect(workspaceState({ ...base, published: true, unpublishedChanges: 1 }).label).toBe(
      'Published - 1 student changed',
    )
    expect(workspaceState({ ...base, published: true }).label).toBe('Published')
  })
})

describe('canPublish', () => {
  it('needs something saved or unsaved changes, and stays open after a publish', () => {
    const published = { ...base, published: true }
    expect(canPublish(base)).toBe(true)
    expect(canPublish(published)).toBe(true)
    expect(canPublish({ ...base, savedVersion: null })).toBe(false)
    expect(canPublish({ ...base, savedVersion: null, unsavedChanges: 1 })).toBe(true)
  })
})

describe('nothingToPublish', () => {
  it('is true only when the published state is current and no email is due', () => {
    const published = { ...base, published: true }
    expect(nothingToPublish(base, 0, true)).toBe(false)
    expect(nothingToPublish(published, 0, true)).toBe(true)
    expect(nothingToPublish(published, 2, true)).toBe(false)
    expect(nothingToPublish(published, 2, false)).toBe(true)
    expect(nothingToPublish({ ...published, unpublishedChanges: 1 }, 0, false)).toBe(false)
  })
})

describe('constraintsChangedSinceRun', () => {
  it('compares the timestamps and needs both', () => {
    const run = '2026-12-04T10:00:00Z'
    expect(
      constraintsChangedSinceRun({ lastRunAt: run, constraintsChangedAt: '2026-12-04T11:00:00Z' }),
    ).toBe(true)
    expect(
      constraintsChangedSinceRun({ lastRunAt: run, constraintsChangedAt: '2026-12-04T09:00:00Z' }),
    ).toBe(false)
    expect(constraintsChangedSinceRun({ lastRunAt: null, constraintsChangedAt: run })).toBe(false)
  })
})
