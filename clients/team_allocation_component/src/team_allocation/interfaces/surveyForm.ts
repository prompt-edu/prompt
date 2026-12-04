import type { Team } from '@tumaet/prompt-shared-state'

import type { PreferenceMode } from './matching'
import type { Skill } from './skill'

export type SurveyForm = {
  teams: Team[]
  skills: Skill[]
  deadline: Date
  preferenceMode: PreferenceMode
  topK: number
  skillsEnabled: boolean
}
