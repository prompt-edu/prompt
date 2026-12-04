import type { PreferenceMode } from '../interfaces/matching'
import type { SkillLevel } from '../interfaces/skillResponse'
import type { SurveyForm } from '../interfaces/surveyForm'
import type { SurveyResponse } from '../interfaces/surveyResponse'

export type SkillRatings = Record<string, SkillLevel | undefined>

// How many teams a student ranks: every team, the top k (fewer when there are fewer teams), or none
export const rankedTeamCount = (mode: PreferenceMode, topK: number, teamCount: number): number => {
  if (mode === 'all') return teamCount
  if (mode === 'top_k') return Math.min(topK, teamCount)
  return 0
}

const formRankCount = (form: SurveyForm): number =>
  rankedTeamCount(form.preferenceMode, form.topK, form.teams.length)

const asksSkills = (form: SurveyForm): boolean => form.skillsEnabled && form.skills.length > 0

export const hasSurveyQuestions = (form: SurveyForm): boolean =>
  formRankCount(form) > 0 || asksSkills(form)

// Starts from the saved ranking when it still fits the teams and the mode. The other teams follow in
// the given shuffled order, so nobody starts with the same bias.
export const initialRanking = (
  form: SurveyForm,
  response: SurveyResponse | undefined,
  shuffledTeamIDs: string[],
): string[] => {
  const teamIDs = new Set(form.teams.map((t) => t.id))
  const saved = [...(response?.teamPreferences ?? [])]
    .sort((a, b) => a.preference - b.preference)
    .map((p) => p.teamID)
  const savedFits =
    saved.length > 0 &&
    saved.length === formRankCount(form) &&
    new Set(saved).size === saved.length &&
    saved.every((id) => teamIDs.has(id))
  if (!savedFits) return shuffledTeamIDs
  return [...saved, ...shuffledTeamIDs.filter((id) => !saved.includes(id))]
}

export const isSurveyComplete = (
  form: SurveyForm,
  ranking: string[],
  ratings: SkillRatings,
): boolean =>
  ranking.length >= formRankCount(form) &&
  (!asksSkills(form) || form.skills.every((skill) => ratings[skill.id] !== undefined))

// Only the ranked part of the order and only the skills the form asks for, as the service rejects more
export const buildSurveyResponse = (
  form: SurveyForm,
  ranking: string[],
  ratings: SkillRatings,
): SurveyResponse => ({
  teamPreferences: ranking
    .slice(0, formRankCount(form))
    .map((teamID, index) => ({ teamID, preference: index + 1 })),
  skillResponses: asksSkills(form)
    ? form.skills.flatMap((skill) => {
        const skillLevel = ratings[skill.id]
        return skillLevel ? [{ skillID: skill.id, skillLevel }] : []
      })
    : [],
})

export const hasSubmittedSurvey = (
  form: SurveyForm,
  response: SurveyResponse | undefined,
): boolean =>
  hasSurveyQuestions(form) &&
  (formRankCount(form) === 0 || (response?.teamPreferences?.length ?? 0) > 0) &&
  (!asksSkills(form) || (response?.skillResponses?.length ?? 0) > 0)
