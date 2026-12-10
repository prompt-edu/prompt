import type { PreferenceMode } from './matching'
import type { Skill } from './skill'

export interface SurveyTeam {
  id: string
  name: string
  description: string
}

export type SurveyForm = {
  teams: SurveyTeam[]
  skills: Skill[]
  deadline: Date
  preferenceMode: PreferenceMode
  topK: number
  skillsEnabled: boolean
}
