import type { Team } from '@tumaet/prompt-shared-state'

import type { MatchingTeam } from './matching'

export type TeamWithSize = Team &
  Pick<MatchingTeam, 'minSize' | 'maxSize'> & {
    description: string
  }

export interface TeamImportError {
  line: number
  message: string
}

export interface TeamImportResult {
  created: number
  updated: number
  constraints: number
  errors: TeamImportError[]
}
