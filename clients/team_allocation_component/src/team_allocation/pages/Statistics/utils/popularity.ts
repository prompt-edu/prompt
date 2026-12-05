import type { TeamPopularityStats } from '../../../interfaces/surveyStatistics'

export const firstChoiceCount = (team: TeamPopularityStats): number =>
  team.preferenceCounts.find((pc) => pc.rank === 1)?.count ?? 0

// Most first choices first, ties go to the team more students ranked at all. The average rank alone
// misleads with top-k, where a team ranked once as 1st beats one ranked 2nd by everybody.
export const byFirstChoices = (teams: TeamPopularityStats[]): TeamPopularityStats[] =>
  [...teams].sort(
    (a, b) => firstChoiceCount(b) - firstChoiceCount(a) || b.responseCount - a.responseCount,
  )
