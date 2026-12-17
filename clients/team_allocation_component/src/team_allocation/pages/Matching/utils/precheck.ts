import type { Workspace } from '../../../interfaces/matching'
import { plural } from '../../../utils/plural'
import type { Board, TeamState } from './board'
import { type AttributeIndex, ruleLabel, studentMatches, toRule } from './constraints'

export interface PrecheckIssue {
  message: string
  tone: 'info' | 'warning' | 'error'
}

export interface Precheck {
  students: number
  seatsMin: number
  /** null when at least one team has no upper size bound. */
  seatsMax: number | null
  locked: number
  issues: PrecheckIssue[]
}

/** A quick look at seats and hard rules before a run. The server diagnoses in full. */
export const precheck = (
  workspace: Pick<Workspace, 'students' | 'constraints' | 'valueLists' | 'config'>,
  board: Board,
  teams: Map<string, TeamState>,
  attributes: AttributeIndex,
): Precheck => {
  const students = workspace.students.length
  let seatsMin = 0
  let seatsMax: number | null = 0
  const issues: PrecheckIssue[] = []

  for (const { team, members, evaluation } of teams.values()) {
    seatsMin += evaluation.minSize ?? 0
    seatsMax =
      seatsMax === null || evaluation.maxSize === null ? null : seatsMax + evaluation.maxSize
    const locked = members.filter((m) => board.placementById.get(m.courseParticipationId)?.locked)
    if (evaluation.maxSize !== null && locked.length > evaluation.maxSize) {
      issues.push({
        message: `${team.name} has ${plural(locked.length, 'locked student')} but room for ${evaluation.maxSize}.`,
        tone: 'error',
      })
    }
  }

  if (seatsMax !== null && students > seatsMax) {
    const missing = students - seatsMax
    issues.push(
      workspace.config.waitlistAllowed
        ? {
            message: `At least ${plural(missing, 'student')} will go to the waitlist.`,
            tone: 'info',
          }
        : {
            message: `${plural(missing, 'seat')} missing and the waitlist is off, so at least ${plural(missing, 'student')} would stay without team. Raise the team sizes or allow a waitlist in Settings.`,
            tone: 'warning',
          },
    )
  }
  if (seatsMin > students) {
    issues.push({
      message: 'Too few students to fill every project to its minimum size.',
      tone: 'warning',
    })
  }

  for (const constraint of workspace.constraints) {
    if (!constraint.active || !constraint.hard || !constraint.min) continue
    const teamCount = constraint.teamIds.length || teams.size
    const needed = teamCount * constraint.min
    const rule = toRule(constraint, workspace.valueLists)
    const available = workspace.students.filter((s) => studentMatches(s, rule)).length
    if (available < needed) {
      issues.push({
        message: `"${ruleLabel(rule, attributes)}" needs ${plural(needed, 'matching student')} in ${plural(teamCount, 'project')}, but the course has only ${available}.`,
        tone: 'warning',
      })
    }
  }

  const locked = [...board.placementById.values()].filter((p) => p.locked && p.teamId).length
  return { students, seatsMin, seatsMax, locked, issues }
}
