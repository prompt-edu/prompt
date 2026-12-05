import type { Team } from '@tumaet/prompt-shared-state'

import type { ConstraintInput, MatchingTeam } from './matching'

export type TeamWithSize = Team &
  Pick<MatchingTeam, 'minSize' | 'maxSize'> & {
    description: string
  }

export interface TeamImportError {
  line: number
  message: string
}

// One row of the file: the project and the constraints it gets
export interface TeamImportProject {
  line: number
  name: string
  exists: boolean
  constraints: ConstraintInput[]
}

export interface TeamImportResult {
  created: number
  updated: number
  constraints: number
  errors: TeamImportError[]
  warnings: TeamImportError[]
  projects: TeamImportProject[]
}
