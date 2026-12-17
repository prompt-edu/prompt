import { describe, expect, it } from 'vitest'
import { inTeam, onWaitlist, student, team, workspace } from '../../Matching/utils/testWorkspace'
import { matchingOverview, totalSeats } from './matchingOverview'

describe('totalSeats', () => {
  it('adds up the maximum sizes', () => {
    expect(totalSeats([team('t1', 1, 4), team('t2', null, 3)])).toBe(7)
    expect(totalSeats([])).toBe(0)
  })

  it('is null when a project has no maximum', () => {
    expect(totalSeats([team('t1', 1, 4), team('t2', 2, null)])).toBeNull()
  })
})

describe('matchingOverview', () => {
  it('counts the draft placements and keeps a state per project', () => {
    const overview = matchingOverview(
      workspace({
        teams: [team('t1', null, 2), team('t2', null, 3)],
        students: [student('a'), student('b'), student('c'), student('d')],
        placements: [inTeam('a', 't1'), inTeam('b', 't2'), onWaitlist('c', 1)],
      }),
    )
    expect(overview.summary).toMatchObject({ students: 4, assigned: 2, waitlisted: 1, unplaced: 1 })
    expect(overview.seats).toBe(5)
    expect(overview.teams.get('t1')?.members.map((m) => m.courseParticipationId)).toEqual(['a'])
  })
})
