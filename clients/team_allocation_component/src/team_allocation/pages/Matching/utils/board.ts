import type {
  Constraint,
  MatchingStudent,
  MatchingTeam,
  Placement,
  ValueList,
  Workspace,
} from '../../../interfaces/matching'
import {
  type AttributeIndex,
  countsToward,
  evaluateTeam,
  type Rule,
  ruleShortLabel,
  rulesForTeam,
  TEAM_SIZE_KEY,
  type TeamEvaluation,
} from './constraints'

export type BoardInput = Pick<Workspace, 'students' | 'teams' | 'placements' | 'exclusions'>

export interface Board {
  studentById: Map<string, MatchingStudent>
  placementById: Map<string, Placement>
  exclusionsById: Map<string, Set<string>>
  membersByTeam: Map<string, MatchingStudent[]>
  /** Not in a team and not on the waitlist. */
  pool: MatchingStudent[]
  /** Ordered by waitlist position. */
  waitlist: MatchingStudent[]
}

export const byName = (a: MatchingStudent, b: MatchingStudent): number =>
  a.lastName.localeCompare(b.lastName) || a.firstName.localeCompare(b.firstName)

export const studentName = (student: Pick<MatchingStudent, 'firstName' | 'lastName'>): string =>
  `${student.firstName} ${student.lastName}`

export type PoolSort = 'name' | 'level' | 'survey'

/** Reorders a list that is already in name order; the sort is stable, so ties stay by name. */
export const sortViews = <T extends { student: MatchingStudent }>(
  views: T[],
  sort: PoolSort,
): T[] => {
  if (sort === 'level') return [...views].sort((a, b) => b.student.level - a.student.level)
  if (sort === 'survey') {
    const answered = (v: T) => (v.student.preferences.length ? 1 : 0)
    return [...views].sort((a, b) => answered(a) - answered(b))
  }
  return views
}

/** Who or what last put the student where they are, or null when the row was never changed. */
export const placementOrigin = (placement: Placement | undefined): string | null => {
  if (!placement) return null
  const by = placement.changedBy ? `by ${placement.changedBy}` : 'by hand'
  switch (placement.changeSource) {
    case 'run':
      return placement.teamId === null && placement.waitlistPosition === null
        ? 'Left without team by the last matching run'
        : 'Placed by the last matching run'
    case 'migration':
      return 'Carried over from the previous allocation'
    case 'manual':
      return placement.locked ? `Locked ${by}` : `Moved ${by}`
    default:
      return null
  }
}

export const buildBoard = ({ students, teams, placements, exclusions }: BoardInput): Board => {
  const placementById = new Map(placements.map((p) => [p.courseParticipationId, p]))
  const exclusionsById = new Map<string, Set<string>>()
  for (const { courseParticipationId, teamId } of exclusions) {
    const set = exclusionsById.get(courseParticipationId) ?? new Set<string>()
    set.add(teamId)
    exclusionsById.set(courseParticipationId, set)
  }
  const membersByTeam = new Map<string, MatchingStudent[]>(teams.map((t) => [t.id, []]))
  const pool: MatchingStudent[] = []
  const waitlisted: [MatchingStudent, number][] = []
  for (const student of [...students].sort(byName)) {
    const placement = placementById.get(student.courseParticipationId)
    const members = placement?.teamId ? membersByTeam.get(placement.teamId) : undefined
    if (members) members.push(student)
    else if (placement?.waitlistPosition != null)
      waitlisted.push([student, placement.waitlistPosition])
    else pool.push(student)
  }
  return {
    studentById: new Map(students.map((s) => [s.courseParticipationId, s])),
    placementById,
    exclusionsById,
    membersByTeam,
    pool,
    waitlist: waitlisted.sort((a, b) => a[1] - b[1]).map(([student]) => student),
  }
}

export type Location = { kind: 'team'; teamId: string } | { kind: 'waitlist' } | { kind: 'pool' }

export const locationOf = (board: Board, id: string): Location => {
  const placement = board.placementById.get(id)
  if (placement?.teamId && board.membersByTeam.has(placement.teamId)) {
    return { kind: 'team', teamId: placement.teamId }
  }
  return placement?.waitlistPosition != null ? { kind: 'waitlist' } : { kind: 'pool' }
}

export const sameLocation = (a: Location, b: Location): boolean =>
  a.kind === b.kind && (a.kind !== 'team' || (b.kind === 'team' && a.teamId === b.teamId))

export const isExcluded = (board: Board, id: string, teamId: string): boolean =>
  board.exclusionsById.get(id)?.has(teamId) ?? false

/** 1 = first choice, null when the student did not rank the team. */
export const rankOf = (student: MatchingStudent, teamId: string): number | null =>
  student.preferences.find((p) => p.teamId === teamId)?.rank ?? null

export interface TeamState {
  team: MatchingTeam
  members: MatchingStudent[]
  rules: Rule[]
  evaluation: TeamEvaluation
}

export const evaluateBoard = (
  teams: MatchingTeam[],
  constraints: Constraint[],
  board: Board,
  valueLists: ValueList[] = [],
): Map<string, TeamState> =>
  new Map(
    teams.map((team) => {
      const members = board.membersByTeam.get(team.id) ?? []
      const rules = rulesForTeam(team, constraints, valueLists)
      return [team.id, { team, members, rules, evaluation: evaluateTeam(rules, members) }]
    }),
  )

export const averageLevel = (members: MatchingStudent[]): number | null => {
  const known = members.filter((m) => m.level > 0)
  return known.length ? known.reduce((sum, m) => sum + m.level, 0) / known.length : null
}

export const averageRank = (members: MatchingStudent[], teamId: string): number | null => {
  const ranks = members.map((m) => rankOf(m, teamId)).filter((r): r is number => r !== null)
  return ranks.length ? ranks.reduce((sum, r) => sum + r, 0) / ranks.length : null
}

export interface BoardSummary {
  students: number
  assigned: number
  waitlisted: number
  unplaced: number
  rulesTotal: number
  rulesMet: number
  hardOpen: number
  softOpen: number
  /** Share of placed students with preferences who got one of their top three, null without any. */
  topThreeShare: number | null
}

export const summarize = (board: Board, teams: Map<string, TeamState>): BoardSummary => {
  let assigned = 0
  let rulesTotal = 0
  let rulesMet = 0
  let hardOpen = 0
  let softOpen = 0
  let ranked = 0
  let topThree = 0
  for (const { team, members, evaluation } of teams.values()) {
    assigned += members.length
    rulesTotal += evaluation.results.length
    rulesMet += evaluation.results.filter((r) => r.state === 'ok').length
    hardOpen += evaluation.hardOpen
    softOpen += evaluation.softOpen
    for (const member of members) {
      if (!member.preferences.length) continue
      ranked += 1
      const rank = rankOf(member, team.id)
      if (rank !== null && rank <= 3) topThree += 1
    }
  }
  return {
    students: board.studentById.size,
    assigned,
    waitlisted: board.waitlist.length,
    unplaced: board.pool.length,
    rulesTotal,
    rulesMet,
    hardOpen,
    softOpen,
    topThreeShare: ranked ? Math.round((100 * topThree) / ranked) : null,
  }
}

/**
 * The 1-based waitlist position for a drop at `destIndex` of the visible (maybe filtered) list,
 * so a drop between two visible students lands between them in the full order.
 */
export const waitlistInsertPosition = (
  order: string[],
  visible: string[],
  sourceId: string,
  destIndex: number,
): number => {
  const full = order.filter((id) => id !== sourceId)
  const shown = visible.filter((id) => id !== sourceId)
  if (destIndex < shown.length) return full.indexOf(shown[destIndex]) + 1
  if (shown.length) return full.indexOf(shown[shown.length - 1]) + 2
  return full.length + 1
}

export interface TeamSuggestion {
  team: MatchingTeam
  rank: number | null
  /** Short labels of open constraints this student would help with. */
  fills: string[]
  size: number
  maxSize: number | null
  full: boolean
}

/** The best teams for a student by open constraints they fill, their preference and room left. */
export const suggestTeams = (
  student: MatchingStudent,
  teams: Map<string, TeamState>,
  board: Board,
  attributes: AttributeIndex,
  query = '',
  limit = 6,
): TeamSuggestion[] => {
  const location = locationOf(board, student.courseParticipationId)
  const search = query.trim().toLowerCase()
  const maxRank = Math.max(0, ...student.preferences.map((p) => p.rank))
  return [...teams.values()]
    .filter(
      ({ team }) =>
        !(location.kind === 'team' && location.teamId === team.id) &&
        !isExcluded(board, student.courseParticipationId, team.id) &&
        (!search || team.name.toLowerCase().includes(search)),
    )
    .map(({ team, members, evaluation }) => {
      const matching = evaluation.results.filter(
        (r) => r.rule.attributeKey !== TEAM_SIZE_KEY && countsToward(student, r.rule),
      )
      const fills = matching
        .filter((r) => r.state === 'open')
        .map((r) => ruleShortLabel(r.rule, attributes))
      const overflows = matching.filter((r) => r.rule.max !== null && r.count >= r.rule.max).length
      const rank = rankOf(student, team.id)
      const full = evaluation.maxSize !== null && members.length >= evaluation.maxSize
      const score =
        fills.length * 10 +
        (rank !== null && maxRank ? ((maxRank - rank + 1) / maxRank) * 5 : 0) +
        (full ? -5 : 1) -
        overflows * 3
      return {
        suggestion: { team, rank, fills, size: members.length, maxSize: evaluation.maxSize, full },
        score,
      }
    })
    .sort(
      (a, b) => b.score - a.score || a.suggestion.team.name.localeCompare(b.suggestion.team.name),
    )
    .slice(0, limit)
    .map(({ suggestion }) => suggestion)
}
