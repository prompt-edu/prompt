import type { MatchingTeam, Workspace } from '../../../interfaces/matching'
import {
  type BoardSummary,
  buildBoard,
  evaluateBoard,
  summarize,
  type TeamState,
} from '../../Matching/utils/board'

export interface MatchingOverview {
  summary: BoardSummary
  teams: Map<string, TeamState>
  /** Sum of the maximum project sizes, null when a project has no maximum. */
  seats: number | null
}

export const totalSeats = (teams: MatchingTeam[]): number | null =>
  teams.some((team) => team.maxSize === null)
    ? null
    : teams.reduce((sum, team) => sum + (team.maxSize ?? 0), 0)

/** Counts and project states of the draft on the matching board. */
export const matchingOverview = (
  workspace: Pick<
    Workspace,
    'students' | 'teams' | 'placements' | 'exclusions' | 'constraints' | 'valueLists'
  >,
): MatchingOverview => {
  const board = buildBoard(workspace)
  const teams = evaluateBoard(workspace.teams, workspace.constraints, board, workspace.valueLists)
  return { summary: summarize(board, teams), teams, seats: totalSeats(workspace.teams) }
}
