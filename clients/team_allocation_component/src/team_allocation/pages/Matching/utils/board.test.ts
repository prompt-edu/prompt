import { describe, expect, it } from 'vitest'
import {
  buildBoard,
  evaluateBoard,
  placementOrigin,
  sortViews,
  suggestTeams,
  summarize,
  waitlistInsertPosition,
} from './board'
import { attributeIndex } from './constraints'
import { precheck } from './precheck'
import { constraint, inTeam, onWaitlist, student, team, workspace } from './testWorkspace'

const prefs = (...teamIds: string[]) => teamIds.map((teamId, i) => ({ teamId, rank: i + 1 }))

const ws = workspace({
  teams: [team('t1', 1, 2), team('t2', null, 3), team('t3', null, 1)],
  constraints: [constraint('female', { min: 1, teamIds: ['t2'] })],
  students: [
    student('a', { gender: ['female'] }, { preferences: prefs('t1', 't2', 't3') }),
    student('b', { gender: ['male'] }, { preferences: prefs('t3', 't1', 't2') }),
    student('c', { gender: ['female'] }, { preferences: prefs('t3', 't2', 't1') }),
    student('d'),
    student('e'),
  ],
  placements: [inTeam('a', 't1', true), inTeam('b', 't2'), onWaitlist('e', 2), onWaitlist('d', 1)],
  exclusions: [{ courseParticipationId: 'c', teamId: 't3' }],
})

describe('buildBoard', () => {
  const board = buildBoard(ws)

  it('sorts students into teams, the ordered waitlist and the pool', () => {
    expect(board.membersByTeam.get('t1')?.map((s) => s.courseParticipationId)).toEqual(['a'])
    expect(board.waitlist.map((s) => s.courseParticipationId)).toEqual(['d', 'e'])
    expect(board.pool.map((s) => s.courseParticipationId)).toEqual(['c'])
  })

  it('summarizes assignments, rules and top three choices', () => {
    const summary = summarize(board, evaluateBoard(ws.teams, ws.constraints, board))
    expect(summary).toMatchObject({
      students: 5,
      assigned: 2,
      waitlisted: 2,
      unplaced: 1,
      // three team sizes and the female constraint of t2, which is open
      rulesTotal: 4,
      rulesMet: 3,
      softOpen: 1,
      topThreeShare: 100,
    })
  })
})

describe('suggestTeams', () => {
  const board = buildBoard(ws)
  const teams = evaluateBoard(ws.teams, ws.constraints, board)

  it('puts the team that needs the student first and skips excluded teams', () => {
    const c = board.studentById.get('c')
    if (!c) throw new Error('missing student')
    const suggestions = suggestTeams(c, teams, board, attributeIndex([]))
    expect(suggestions.map((s) => s.team.id)).toEqual(['t2', 't1'])
    expect(suggestions[0]).toMatchObject({ fills: ['female'], rank: 2, full: false })
  })

  it('filters by name and leaves out the current team', () => {
    const a = board.studentById.get('a')
    if (!a) throw new Error('missing student')
    expect(
      suggestTeams(a, teams, board, attributeIndex([]), 'team t').map((s) => s.team.id),
    ).toEqual(['t2', 't3'])
  })
})

describe('sortViews', () => {
  const views = [
    student('a', {}, { level: 0, preferences: prefs('t1') }),
    student('b', {}, { level: 2 }),
    student('c', {}, { level: 5, preferences: prefs('t2') }),
    student('d', {}, { level: 2, preferences: prefs('t1') }),
  ].map((s) => ({ student: s }))
  const ids = (list: typeof views) => list.map((v) => v.student.courseParticipationId)

  it('keeps the name order', () => {
    expect(sortViews(views, 'name')).toBe(views)
  })

  it('puts the highest level first and unknown levels last, ties by name', () => {
    expect(ids(sortViews(views, 'level'))).toEqual(['c', 'b', 'd', 'a'])
  })

  it('puts students without a survey answer first', () => {
    expect(ids(sortViews(views, 'survey'))).toEqual(['b', 'a', 'c', 'd'])
  })
})

describe('waitlistInsertPosition', () => {
  const order = ['a', 'b', 'c', 'd']

  it('maps an unfiltered drop to its final position', () => {
    expect(waitlistInsertPosition(order, order, 'a', 2)).toBe(3)
    expect(waitlistInsertPosition(order, order, 'd', 0)).toBe(1)
    expect(waitlistInsertPosition(order, order, 'x', 4)).toBe(5)
  })

  it('lands between the visible neighbors of a filtered list', () => {
    expect(waitlistInsertPosition(order, ['a', 'd'], 'a', 0)).toBe(3)
    expect(waitlistInsertPosition(order, ['b', 'd'], 'd', 0)).toBe(2)
    expect(waitlistInsertPosition(order, ['b'], 'x', 1)).toBe(3)
    expect(waitlistInsertPosition(order, [], 'x', 0)).toBe(5)
  })
})

describe('precheck', () => {
  it('blocks when seats are missing without a waitlist and flags short hard minimums', () => {
    const tight = workspace({
      ...ws,
      teams: [team('t1', 1, 2), team('t2', null, 1)],
      constraints: [constraint('mac', { attributeKey: 'device', value: 'MacBook', hard: true })],
    })
    const board = buildBoard(tight)
    const result = precheck(
      tight,
      board,
      evaluateBoard(tight.teams, tight.constraints, board),
      attributeIndex([]),
    )
    expect(result).toMatchObject({ students: 5, seatsMin: 1, seatsMax: 3, locked: 1 })
    expect(result.issues.map((i) => i.tone)).toEqual(['warning', 'warning'])
    expect(result.issues[0].message).toMatch(/^2 seats missing and the waitlist is off/)
  })

  it('only informs when the waitlist takes the rest', () => {
    const withWaitlist = workspace({
      ...ws,
      teams: [team('t1', 1, 2)],
      config: { ...ws.config, waitlistAllowed: true },
    })
    const board = buildBoard(withWaitlist)
    const result = precheck(
      withWaitlist,
      board,
      evaluateBoard(withWaitlist.teams, [], board),
      attributeIndex([]),
    )
    expect(result.issues).toEqual([
      { message: 'At least 3 students will go to the waitlist.', tone: 'info' },
    ])
  })

  it('counts only hard size rules as seats', () => {
    const soft = workspace({
      ...ws,
      teams: [team('t1', null, null)],
      constraints: [
        constraint('ideal', { attributeKey: 'teamSize', min: 3, max: 3, hard: false }),
        constraint('cap', { attributeKey: 'teamSize', min: null, max: 10, hard: true }),
      ],
    })
    const board = buildBoard(soft)
    const result = precheck(
      soft,
      board,
      evaluateBoard(soft.teams, soft.constraints, board),
      attributeIndex([]),
    )
    expect(result).toMatchObject({ seatsMin: 0, seatsMax: 10, issues: [] })
  })
})

describe('placementOrigin', () => {
  it('names the run, the migration or the person who changed the row', () => {
    expect(placementOrigin(undefined)).toBeNull()
    expect(placementOrigin(inTeam('a', 't1'))).toBeNull()
    expect(placementOrigin({ ...inTeam('a', 't1'), changeSource: 'run' })).toBe(
      'Placed by the last matching run',
    )
    expect(placementOrigin({ ...onWaitlist('a', 1), changeSource: 'run' })).toBe(
      'Placed by the last matching run',
    )
    expect(placementOrigin({ ...inTeam('a', 't1'), teamId: null, changeSource: 'run' })).toBe(
      'Left without team by the last matching run',
    )
    expect(placementOrigin({ ...inTeam('a', 't1'), changeSource: 'migration' })).toBe(
      'Carried over from the previous allocation',
    )
    expect(
      placementOrigin({ ...inTeam('a', 't1'), changeSource: 'manual', changedBy: 'Ana Lee' }),
    ).toBe('Moved by Ana Lee')
    expect(
      placementOrigin({ ...inTeam('a', 't1', true), changeSource: 'manual', changedBy: 'Ana Lee' }),
    ).toBe('Locked by Ana Lee')
    expect(placementOrigin({ ...inTeam('a', 't1'), changeSource: 'manual' })).toBe('Moved by hand')
  })
})
