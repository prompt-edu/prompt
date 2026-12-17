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

const savedRanking = (response: SurveyResponse | undefined): string[] =>
  [...(response?.teamPreferences ?? [])]
    .sort((a, b) => a.preference - b.preference)
    .map((p) => p.teamID)

// False once the teams or the number of ranked teams changed after the student submitted
export const savedRankingFits = (
  form: SurveyForm,
  response: SurveyResponse | undefined,
): boolean => {
  const count = formRankCount(form)
  if (count === 0) return true
  const teamIDs = new Set(form.teams.map((t) => t.id))
  const saved = savedRanking(response)
  return (
    saved.length === count &&
    new Set(saved).size === saved.length &&
    saved.every((id) => teamIDs.has(id))
  )
}

// Starts from the saved ranking when it still fits the teams and the mode. The other teams follow in
// the given shuffled order, so nobody starts with the same bias.
export const initialRanking = (
  form: SurveyForm,
  response: SurveyResponse | undefined,
  shuffledTeamIDs: string[],
): string[] => {
  if (formRankCount(form) === 0 || !savedRankingFits(form, response)) return shuffledTeamIDs
  const saved = savedRanking(response)
  return [...saved, ...shuffledTeamIDs.filter((id) => !saved.includes(id))]
}

// The random starting order is no answer: the student must have moved a team, or kept a saved ranking
export const isSurveyComplete = (
  form: SurveyForm,
  ranking: string[],
  ratings: SkillRatings,
  rankingChosen: boolean,
): boolean =>
  (formRankCount(form) === 0 || (rankingChosen && ranking.length >= formRankCount(form))) &&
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
  response !== undefined &&
  savedRankingFits(form, response) &&
  (!asksSkills(form) ||
    form.skills.every((skill) => response.skillResponses.some((r) => r.skillID === skill.id)))
