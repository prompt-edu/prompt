import { useMemo, useRef } from 'react'
import type { MatchingStudent, Workspace } from '../../../interfaces/matching'
import {
  type Board,
  type BoardSummary,
  buildBoard,
  evaluateBoard,
  summarize,
  type TeamState,
} from '../utils/board'

/** What a student card shows, kept stable between renders when nothing about it changed. */
export interface CardView {
  student: MatchingStudent
  locked: boolean
  excluded: number
  waitlistPosition: number | null
  waitlistManual: boolean
}

export const POOL = 'pool'
export const WAITLIST = 'waitlist'

export interface BoardModel {
  board: Board
  teams: Map<string, TeamState>
  /** Card views per team id, POOL and WAITLIST. */
  views: Map<string, CardView[]>
  summary: BoardSummary
}

const sameView = (a: CardView, b: CardView) =>
  a.student === b.student &&
  a.locked === b.locked &&
  a.excluded === b.excluded &&
  a.waitlistPosition === b.waitlistPosition &&
  a.waitlistManual === b.waitlistManual

const sameItems = <T>(a: T[], b: T[]) => a.length === b.length && a.every((x, i) => x === b[i])

/**
 * Derives the board from the workspace. Unchanged columns keep their arrays and team states, so a
 * move re-renders only the columns it touches, which keeps 150 teams and 1000 students smooth.
 */
export const useBoardModel = (workspace: Workspace): BoardModel => {
  const previous = useRef<{
    model: BoardModel
    constraints: Workspace['constraints']
    valueLists: Workspace['valueLists']
  } | null>(null)
  const { students, teams, placements, exclusions, constraints, valueLists } = workspace

  return useMemo(() => {
    const board = buildBoard({ students, teams, placements, exclusions })
    // A changed list changes the rules too, so it counts as a constraint change
    const before =
      previous.current?.constraints === constraints && previous.current.valueLists === valueLists
        ? previous.current.model
        : null

    for (const [teamId, members] of board.membersByTeam) {
      const old = previous.current?.model.board.membersByTeam.get(teamId)
      if (old && sameItems(old, members)) board.membersByTeam.set(teamId, old)
    }

    const fresh = evaluateBoard(teams, constraints, board, valueLists)
    const teamStates = new Map<string, TeamState>()
    for (const [teamId, state] of fresh) {
      const old = before?.teams.get(teamId)
      teamStates.set(
        teamId,
        old && old.team === state.team && old.members === state.members ? old : state,
      )
    }

    const toViews = (key: string, list: MatchingStudent[]): CardView[] => {
      const oldViews = previous.current?.model.views.get(key) ?? []
      const oldById = new Map(oldViews.map((v) => [v.student.courseParticipationId, v]))
      const next = list.map((student) => {
        const id = student.courseParticipationId
        const placement = board.placementById.get(id)
        const view: CardView = {
          student,
          locked: placement?.locked ?? false,
          excluded: board.exclusionsById.get(id)?.size ?? 0,
          waitlistPosition: placement?.waitlistPosition ?? null,
          waitlistManual: placement?.waitlistManual ?? false,
        }
        const old = oldById.get(id)
        return old && sameView(old, view) ? old : view
      })
      return sameItems(oldViews, next) ? oldViews : next
    }

    const views = new Map<string, CardView[]>()
    for (const [teamId, members] of board.membersByTeam) views.set(teamId, toViews(teamId, members))
    views.set(POOL, toViews(POOL, board.pool))
    views.set(WAITLIST, toViews(WAITLIST, board.waitlist))

    const model = { board, teams: teamStates, views, summary: summarize(board, teamStates) }
    previous.current = { model, constraints, valueLists }
    return model
  }, [students, teams, placements, exclusions, constraints, valueLists])
}
