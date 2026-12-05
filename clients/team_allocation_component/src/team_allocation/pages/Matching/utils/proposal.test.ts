import { describe, expect, it } from 'vitest'
import { buildBoard, evaluateBoard } from './board'
import { compareProposal } from './proposal'
import { aggregate, metricOptions } from './statistics'
import { inTeam, onWaitlist, student, team, workspace } from './testWorkspace'

const prefs = (...teamIds: string[]) => teamIds.map((teamId, i) => ({ teamId, rank: i + 1 }))

const ws = workspace({
  teams: [team('t1'), team('t2')],
  students: [
    student('a', { gender: ['female'] }, { preferences: prefs('t1', 't2'), level: 5 }),
    student('b', { gender: ['male'] }, { preferences: prefs('t2', 't1'), level: 2 }),
    student('c', {}, { level: 0 }),
  ],
  placements: [inTeam('a', 't2'), inTeam('b', 't2')],
  attributes: [
    {
      key: 'gender',
      label: 'Gender',
      type: 'category',
      source: 'profile',
      values: [
        { value: 'male', label: 'Male', count: 1 },
        { value: 'female', label: 'Female', count: 1 },
      ],
    },
  ],
})

describe('compareProposal', () => {
  it('counts moved and kept students and both rank histograms', () => {
    const comparison = compareProposal(ws, [
      inTeam('a', 't1'),
      inTeam('b', 't2'),
      onWaitlist('c', 1),
    ])
    expect(comparison.moved).toBe(2)
    expect(comparison.kept).toBe(1)
    expect(comparison.beforeRanks).toEqual([1, 1, 0, 0, 0])
    expect(comparison.afterRanks).toEqual([2, 0, 0, 0, 0])
    expect(comparison.before).toMatchObject({ assigned: 2, unplaced: 1, waitlisted: 0 })
    expect(comparison.after).toMatchObject({ assigned: 2, unplaced: 0, waitlisted: 1 })
  })

  it('treats students missing from the proposal as the pool', () => {
    expect(compareProposal(ws, []).after.unplaced).toBe(3)
  })
})

describe('statistics', () => {
  const metrics = metricOptions(ws)
  const board = buildBoard(ws)
  const teams = [...evaluateBoard(ws.teams, [], board).values()]

  it('offers preferences, level and category attributes', () => {
    expect(metrics.map((m) => m.key)).toEqual(['preference', 'level', 'gender'])
    expect(metricOptions({ ...ws, config: { ...ws.config, surveyEnabled: false } })[0].key).toBe(
      'level',
    )
  })

  it('aggregates the chosen metric over placed students per team', () => {
    const byPreference = aggregate(metrics[0], teams)
    expect(byPreference.total).toBe(2)
    expect(byPreference.totals).toEqual([1, 1, 0, 0])
    const byLevel = aggregate(metrics[1], teams)
    expect(byLevel.teams[1].memberSegments).toEqual([0, 3])
    const byGender = aggregate(metrics[2], teams)
    expect(byGender.totals).toEqual([1, 1, 0])
  })
})
