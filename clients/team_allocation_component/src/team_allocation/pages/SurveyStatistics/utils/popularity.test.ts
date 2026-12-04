import { describe, expect, it } from 'vitest'
import type { TeamPopularityStats } from '../../../interfaces/surveyStatistics'
import { byFirstChoices } from './popularity'

const team = (teamName: string, firstChoices: number, responseCount: number, avg: number | null) =>
  ({
    teamId: teamName,
    teamName,
    avgPreference: avg,
    responseCount,
    preferenceCounts: firstChoices > 0 ? [{ rank: 1, count: firstChoices }] : [],
  }) satisfies TeamPopularityStats

describe('byFirstChoices', () => {
  it('orders by first choices, then by how often a team was ranked, not by average rank', () => {
    const once = team('Once', 1, 1, 1)
    const often = team('Often', 3, 10, 1.8)
    const ranked = team('Ranked', 0, 6, 2)
    const never = team('Never', 0, 0, null)
    expect(byFirstChoices([never, once, ranked, often]).map((t) => t.teamName)).toEqual([
      'Often',
      'Once',
      'Ranked',
      'Never',
    ])
  })
})
