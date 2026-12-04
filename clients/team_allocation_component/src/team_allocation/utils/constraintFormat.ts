import type {
  AttributeDef,
  ConstraintInput,
  ConstraintOperator,
  MatchingTeam,
} from '../interfaces/matching'
import { levelLabel } from './level'

// Counts every member of a team, so it has no operator and no value
export const TEAM_SIZE_KEY = 'teamSize'

export const OPERATOR_LABELS: Record<ConstraintOperator, string> = {
  eq: 'is',
  neq: 'is not',
  gte: 'at least',
  lte: 'at most',
}

// For a key the catalog no longer has, for example a deleted skill, so the lecturer can change it
export const unknownAttributeLabel = (key: string): string => `Unknown attribute (${key})`

export const operatorsFor = (attribute: AttributeDef | undefined): ConstraintOperator[] =>
  attribute?.type === 'level' || attribute?.type === 'number'
    ? ['eq', 'neq', 'gte', 'lte']
    : ['eq', 'neq']

export const attributeValueLabel = (attribute: AttributeDef | undefined, value: string): string =>
  attribute?.values.find((v) => v.value === value)?.label ??
  (attribute?.type === 'level' ? levelLabel(Number(value)) : value)

export const formatBounds = (min: number | null, max: number | null): string => {
  if (min !== null && max !== null) return min === max ? `exactly ${min}` : `${min}-${max}`
  if (min !== null) return `min ${min}`
  if (max !== null) return `max ${max}`
  return 'any'
}

export const formatTeamSize = (team: Pick<MatchingTeam, 'minSize' | 'maxSize'>): string =>
  team.minSize === null && team.maxSize === null
    ? 'No size'
    : formatBounds(team.minSize, team.maxSize)

type ConstraintRule = Pick<ConstraintInput, 'attributeKey' | 'operator' | 'value'>

export const formatConstraint = (
  constraint: ConstraintRule,
  attributes: AttributeDef[],
): string => {
  if (constraint.attributeKey === TEAM_SIZE_KEY) return 'Team size'
  const attribute = attributes.find((a) => a.key === constraint.attributeKey)
  return `${attribute?.label ?? unknownAttributeLabel(constraint.attributeKey)} ${OPERATOR_LABELS[constraint.operator]} ${attributeValueLabel(attribute, constraint.value)}`
}

export const formatConstraintChip = (
  constraint: ConstraintRule & Pick<ConstraintInput, 'min' | 'max' | 'hard'>,
  attributes: AttributeDef[],
): string =>
  `${formatConstraint(constraint, attributes)}: ${formatBounds(constraint.min, constraint.max)}${constraint.hard ? '' : ' (soft)'}`

const isCount = (n: number | null): boolean => n === null || (Number.isInteger(n) && n >= 0)

// Mirrors the service's checks, so the form can explain a problem before sending it
export const validateConstraintInput = (input: ConstraintInput): string | null => {
  if (!input.attributeKey) return 'Choose an attribute.'
  if (input.attributeKey !== TEAM_SIZE_KEY && !input.value.trim()) return 'Choose a value.'
  if (input.min === null && input.max === null) return 'Set a minimum, a maximum or both.'
  if (!isCount(input.min) || !isCount(input.max)) return 'Counts must be whole numbers from 0.'
  if (input.min !== null && input.max !== null && input.min > input.max)
    return 'The minimum must not be larger than the maximum.'
  if (!input.hard && (!Number.isInteger(input.weight) || input.weight < 1 || input.weight > 100))
    return 'The weight must be between 1 and 100.'
  return null
}

// A set size is a hard bound: 0 <= min <= max and max >= 1, either may be empty
export const validateTeamSize = (minSize: number | null, maxSize: number | null): string | null => {
  if (minSize !== null && (!Number.isInteger(minSize) || minSize < 0))
    return 'The minimum size must be a whole number from 0.'
  if (maxSize !== null && (!Number.isInteger(maxSize) || maxSize < 1))
    return 'The maximum size must be a whole number from 1.'
  if (minSize !== null && maxSize !== null && minSize > maxSize)
    return 'The minimum size must not be larger than the maximum size.'
  return null
}
