import type { MatchingConfigInput } from '../interfaces/matching'

const inRange = (value: number, min: number, max: number): boolean =>
  Number.isInteger(value) && value >= min && value <= max

// The same ranges the service and its database enforce, checked before saving
export const validateMatchingConfig = (config: MatchingConfigInput): string | null => {
  if (!inRange(config.topK, 1, Number.MAX_SAFE_INTEGER))
    return 'The number of ranked teams must be at least 1.'
  if (!inRange(config.preferenceWeight, 0, 100) || !inRange(config.constraintWeight, 0, 100))
    return 'The weights must be whole numbers between 0 and 100.'
  if (!inRange(config.timeLimitSeconds, 1, 300))
    return 'The time limit must be between 1 and 300 seconds.'
  if (config.cardAttributes.length > 2) return 'Pick at most two card attributes.'
  return null
}
