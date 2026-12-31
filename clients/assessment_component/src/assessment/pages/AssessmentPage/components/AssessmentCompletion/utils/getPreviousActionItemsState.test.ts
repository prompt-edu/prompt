import { describe, expect, it } from 'vitest'

import type { PreviousAssessment } from '../../../../../interfaces/actionItem'
import { getPreviousActionItemsState } from './getPreviousActionItemsState'

const previousAssessment: PreviousAssessment = {
  coursePhaseID: 'phase-0',
  completedAt: '2026-11-14T10:00:00Z',
  actionItems: [
    {
      id: 'action-item-1',
      coursePhaseID: 'phase-0',
      courseParticipationID: 'participation-1',
      action: 'Speak up in standups',
      createdAt: new Date('2026-11-13T10:00:00Z'),
      author: 'Tutor',
    },
  ],
}

describe('getPreviousActionItemsState', () => {
  it('is loading until the previous assessment is resolved', () => {
    expect(
      getPreviousActionItemsState({ isPending: true, isError: false, data: undefined }),
    ).toEqual({ kind: 'loading' })
  })

  it('shows the previous assessment once it is resolved', () => {
    expect(
      getPreviousActionItemsState({ isPending: false, isError: false, data: previousAssessment }),
    ).toEqual({ kind: 'present', previousAssessment })
  })

  it('keeps a previous assessment without action items', () => {
    const withoutActionItems = { ...previousAssessment, actionItems: [] }

    expect(
      getPreviousActionItemsState({ isPending: false, isError: false, data: withoutActionItems }),
    ).toEqual({ kind: 'present', previousAssessment: withoutActionItems })
  })

  it('is empty when there is no previous assessment', () => {
    expect(getPreviousActionItemsState({ isPending: false, isError: false, data: null })).toEqual({
      kind: 'none',
    })
  })

  it('fails when the previous assessment cannot be resolved', () => {
    expect(
      getPreviousActionItemsState({ isPending: false, isError: true, data: undefined }),
    ).toEqual({ kind: 'failed' })
  })
})
