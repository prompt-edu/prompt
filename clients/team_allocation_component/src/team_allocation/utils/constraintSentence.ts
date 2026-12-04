import type { AttributeDef, ConstraintInput } from '../interfaces/matching'
import { formatConstraint, TEAM_SIZE_KEY, validateConstraintInput } from './constraintFormat'

const countText = (min: number | null, max: number | null): string => {
  if (max === 0) return 'no'
  if (min !== null && max !== null) return min === max ? `exactly ${min}` : `${min} to ${max}`
  return min !== null ? `at least ${min}` : `at most ${max}`
}

/**
 * "Every project must have at least 1 student where Gender is Female." for the preview of the
 * constraint form, or null while the rule is incomplete or invalid.
 */
export const constraintSentence = (
  input: ConstraintInput,
  attributes: AttributeDef[],
  subject: string,
): string | null => {
  // The weight does not change the sentence
  if (validateConstraintInput({ ...input, hard: true })) return null
  const largest = input.max ?? input.min
  const students = largest === 1 ? 'student' : 'students'
  const where =
    input.attributeKey === TEAM_SIZE_KEY ? '' : ` where ${formatConstraint(input, attributes)}`
  return `${subject} ${input.hard ? 'must' : 'should'} have ${countText(input.min, input.max)} ${students}${where}.`
}
