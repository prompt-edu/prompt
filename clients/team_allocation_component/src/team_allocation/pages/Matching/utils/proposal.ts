import type { Placement, Workspace } from '../../../interfaces/matching'
import {
  type Board,
  type BoardSummary,
  buildBoard,
  evaluateBoard,
  locationOf,
  rankOf,
  sameLocation,
  summarize,
} from './board'

export const RANK_BUCKETS = ['1st choice', '2nd choice', '3rd choice', 'Lower', 'Not ranked']

/** Placed students per preference bucket, in the order of RANK_BUCKETS. */
export const rankHistogram = (board: Board): number[] => {
  const histogram = RANK_BUCKETS.map(() => 0)
  for (const [teamId, members] of board.membersByTeam) {
    for (const member of members) {
      const rank = rankOf(member, teamId)
      histogram[rank === null ? 4 : Math.min(rank, 4) - 1] += 1
    }
  }
  return histogram
}

export interface ProposalComparison {
  before: BoardSummary
  after: BoardSummary
  beforeRanks: number[]
  afterRanks: number[]
  /** Students whose place differs between draft and proposal. */
  moved: number
  /** Students who stay where they are. */
  kept: number
}

type CompareInput = Pick<
  Workspace,
  'students' | 'teams' | 'placements' | 'exclusions' | 'constraints' | 'valueLists'
>

export const compareProposal = (
  workspace: CompareInput,
  proposal: Placement[],
  current: Board = buildBoard(workspace),
): ProposalComparison => {
  const proposed = buildBoard({ ...workspace, placements: proposal })
  const moved = workspace.students.filter(
    (s) =>
      !sameLocation(
        locationOf(current, s.courseParticipationId),
        locationOf(proposed, s.courseParticipationId),
      ),
  ).length
  return {
    before: summarize(
      current,
      evaluateBoard(workspace.teams, workspace.constraints, current, workspace.valueLists),
    ),
    after: summarize(
      proposed,
      evaluateBoard(workspace.teams, workspace.constraints, proposed, workspace.valueLists),
    ),
    beforeRanks: rankHistogram(current),
    afterRanks: rankHistogram(proposed),
    moved,
    kept: workspace.students.length - moved,
  }
}
