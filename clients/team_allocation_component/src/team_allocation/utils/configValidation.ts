import type { MatchingConfigInput } from '../interfaces/matching'

const inRange = (value: number, min: number, max: number): boolean =>
  Number.isInteger(value) && value >= min && value <= max

// The service stores it as INT
const MAX_TOP_K = 2_147_483_647
const validTopK = (topK: number) => inRange(topK, 1, MAX_TOP_K)
const validWeight = (weight: number) => inRange(weight, 0, 100)

// The fields the settings show; a hidden one is neither checked nor taken from the form
const asksTopK = (config: MatchingConfigInput) =>
  config.surveyEnabled && config.preferenceMode === 'top_k'
const usesPreferences = (config: MatchingConfigInput) =>
  config.surveyEnabled && config.preferenceMode !== 'none'

// The same ranges the service and its database enforce, checked before saving
export const validateMatchingConfig = (config: MatchingConfigInput): string | null => {
  if (asksTopK(config) && !validTopK(config.topK))
    return 'The number of ranked teams must be at least 1.'
  if (
    (usesPreferences(config) && !validWeight(config.preferenceWeight)) ||
    !validWeight(config.constraintWeight)
  )
    return 'The weights must be whole numbers between 0 and 100.'
  if (!inRange(config.timeLimitSeconds, 1, 300))
    return 'The time limit must be between 1 and 300 seconds.'
  if (config.cardAttributes.length > 2) return 'Pick at most two card attributes.'
  return null
}

// A hidden field left empty or out of range goes back to its saved value, which the service accepts
export const withValidHiddenFields = (
  config: MatchingConfigInput,
  saved: MatchingConfigInput,
): MatchingConfigInput => ({
  ...config,
  topK: asksTopK(config) || validTopK(config.topK) ? config.topK : saved.topK,
  preferenceWeight:
    usesPreferences(config) || validWeight(config.preferenceWeight)
      ? config.preferenceWeight
      : saved.preferenceWeight,
})
