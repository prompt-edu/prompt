import type { Workspace } from '../../../interfaces/matching'
import type { Board, TeamState } from './board'
import { type AttributeIndex, ruleLabel, studentMatches } from './constraints'

export interface PrecheckIssue {
  message: string
  /** The run cannot place everyone: seats are missing and there is no waitlist. */
  blocking: boolean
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
  workspace: Pick<Workspace, 'students' | 'constraints' | 'config'>,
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
        message: `${team.name} has ${locked.length} locked students but room for ${evaluation.maxSize}.`,
        blocking: false,
        tone: 'error',
      })
    }
  }

  if (seatsMax !== null && students > seatsMax) {
    const missing = students - seatsMax
    issues.push(
      workspace.config.waitlistAllowed
        ? {
            message: `At least ${missing} students will go to the waitlist.`,
            blocking: false,
            tone: 'info',
          }
        : {
            message: `${missing} seats are missing and the waitlist is off. Raise the team sizes or allow a waitlist in Setup.`,
            blocking: true,
            tone: 'error',
          },
    )
  }
  if (seatsMin > students) {
    issues.push({
      message: 'Too few students to fill every project to its minimum size.',
      blocking: false,
      tone: 'warning',
    })
  }

  for (const constraint of workspace.constraints) {
    if (!constraint.active || !constraint.hard || !constraint.min) continue
    const teamCount = constraint.teamIds.length || teams.size
    const needed = teamCount * constraint.min
    const available = workspace.students.filter((s) => studentMatches(s, constraint)).length
    if (available < needed) {
      issues.push({
        message: `"${ruleLabel(constraint, attributes)}" needs ${needed} matching students in ${teamCount} projects, but only ${available} exist.`,
        blocking: false,
        tone: 'warning',
      })
    }
  }

  const locked = [...board.placementById.values()].filter((p) => p.locked && p.teamId).length
  return { students, seatsMin, seatsMax, locked, issues }
}
