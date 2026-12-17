import { createContext, useContext } from 'react'
import type { MatchingConfig, MatchingTeam, Op, Workspace } from '../../interfaces/matching'
import type { BoardModel } from './hooks/useBoardModel'
import type { AttributeIndex } from './utils/constraints'

export type MoveTarget =
  | { kind: 'team'; teamId: string }
  | { kind: 'pool' }
  | { kind: 'waitlist'; position?: number }

/** Values that change rarely, safe to read in every card. */
export interface MatchingSettings {
  phaseId: string
  courseId: string
  config: MatchingConfig
  attributes: AttributeIndex
  teamById: Map<string, MatchingTeam>
  runOps: (ops: Op[]) => void
  /** Moves a student, refusing excluded teams with a toast. */
  moveStudent: (courseParticipationId: string, target: MoveTarget) => void
}

/** The live workspace and the board derived from it, for panels and dialogs. */
export interface MatchingData {
  workspace: Workspace
  model: BoardModel
}

export const MatchingSettingsContext = createContext<MatchingSettings | null>(null)
export const MatchingDataContext = createContext<MatchingData | null>(null)

export const useMatchingSettings = (): MatchingSettings => {
  const value = useContext(MatchingSettingsContext)
  if (!value) throw new Error('useMatchingSettings needs the Matching page')
  return value
}

export const useMatchingData = (): MatchingData => {
  const value = useContext(MatchingDataContext)
  if (!value) throw new Error('useMatchingData needs the Matching page')
  return value
}
