import type {
  AttributeDef,
  ConstraintInput,
  ConstraintOperator,
  MatchingTeam,
  ValueList,
} from '../interfaces/matching'
import { levelLabel } from './level'

// Counts every member of a team, so it has no operator and no value
export const TEAM_SIZE_KEY = 'teamSize'

export const OPERATOR_LABELS: Record<ConstraintOperator, string> = {
  eq: 'is',
  neq: 'is not',
  gte: 'at least',
  lte: 'at most',
  in: 'is one of',
  inList: 'is in list',
}

// For a key the catalog no longer has, for example a deleted skill, so the lecturer can change it
export const unknownAttributeLabel = (key: string): string => `Unknown attribute (${key})`

// Country lists hold nationalities, so only the nationality offers them
export const LIST_ATTRIBUTE_KEY = 'nationality'

export const isOrdered = (attribute: AttributeDef | undefined): boolean =>
  attribute?.type === 'level' || attribute?.type === 'number' || attribute?.type === 'language'

export const operatorsFor = (attribute: AttributeDef | undefined): ConstraintOperator[] => {
  if (isOrdered(attribute)) return ['eq', 'neq', 'gte', 'lte']
  return attribute?.key === LIST_ATTRIBUTE_KEY ? ['eq', 'neq', 'in', 'inList'] : ['eq', 'neq', 'in']
}

// The catalog only lists what students have, so these name a value or key no student has yet,
// for example in a constraint from a CSV import
const BUILT_IN_VALUE_LABELS: Record<string, Record<string, string>> = {
  gender: {
    male: 'Male',
    female: 'Female',
    diverse: 'Diverse',
    prefer_not_to_say: 'Prefer not to say',
  },
  studyDegree: { bachelor: 'Bachelor', master: 'Master' },
}

const BUILT_IN_ATTRIBUTES: Pick<AttributeDef, 'key' | 'label' | 'type' | 'source'>[] = [
  { key: 'gender', label: 'Gender', type: 'category', source: 'profile' },
  { key: 'nationality', label: 'Nationality', type: 'category', source: 'profile' },
  { key: 'studyProgram', label: 'Study program', type: 'category', source: 'profile' },
  { key: 'studyDegree', label: 'Study degree', type: 'category', source: 'profile' },
  { key: 'semester', label: 'Semester', type: 'number', source: 'profile' },
  { key: 'device', label: 'Devices', type: 'multi', source: 'phase' },
  { key: 'level', label: 'Level', type: 'level', source: 'phase' },
]

const regionNames = new Intl.DisplayNames(['en'], { type: 'region' })

// Nationalities are ISO codes, "DE" reads as Germany
const countryName = (code: string): string | undefined => {
  try {
    return regionNames.of(code)
  } catch {
    return undefined
  }
}

export const attributeValueLabel = (attribute: AttributeDef | undefined, value: string): string => {
  if (attribute?.key === LIST_ATTRIBUTE_KEY) return countryName(value) ?? value
  return (
    attribute?.values.find((v) => v.value === value)?.label ??
    (attribute && BUILT_IN_VALUE_LABELS[attribute.key]?.[value]) ??
    (attribute?.type === 'level' ? levelLabel(Number(value)) : value)
  )
}

export const formatBounds = (min: number | null, max: number | null): string => {
  if (max === 0) return 'none'
  if (min !== null && max !== null) return min === max ? `exactly ${min}` : `${min}-${max}`
  if (min !== null) return `min ${min}`
  if (max !== null) return `max ${max}`
  return 'any'
}

export const formatTeamSize = (team: Pick<MatchingTeam, 'minSize' | 'maxSize'>): string =>
  team.minSize === null && team.maxSize === null
    ? 'No size'
    : formatBounds(team.minSize, team.maxSize)

type ConstraintRule = Pick<ConstraintInput, 'attributeKey' | 'operator' | 'value' | 'values'>

// "Study program is one of Informatics, Games", "Nationality is in list Embargo". The list name
// comes from the caller, which knows the phase's lists.
export const conditionText = (
  label: string,
  attribute: AttributeDef | undefined,
  rule: Pick<ConstraintInput, 'operator' | 'value' | 'values'>,
  listName: string | undefined,
): string => {
  if (rule.operator === 'inList')
    return `${label} ${OPERATOR_LABELS.inList} ${listName ?? 'a deleted list'}`
  if (rule.operator === 'in' && rule.values.length === 1)
    return `${label} ${OPERATOR_LABELS.eq} ${attributeValueLabel(attribute, rule.values[0])}`
  const value =
    rule.operator === 'in'
      ? rule.values.map((v) => attributeValueLabel(attribute, v)).join(', ')
      : attributeValueLabel(attribute, rule.value)
  return `${label} ${OPERATOR_LABELS[rule.operator]} ${value}`
}

export const formatConstraint = (
  constraint: ConstraintRule,
  attributes: AttributeDef[],
  valueLists: ValueList[] = [],
): string => {
  if (constraint.attributeKey === TEAM_SIZE_KEY) return 'Team size'
  const builtIn = BUILT_IN_ATTRIBUTES.find((a) => a.key === constraint.attributeKey)
  const attribute =
    attributes.find((a) => a.key === constraint.attributeKey) ??
    (builtIn && { ...builtIn, values: [] })
  return conditionText(
    attribute?.label ?? unknownAttributeLabel(constraint.attributeKey),
    attribute,
    constraint,
    valueLists.find((list) => list.id === constraint.value)?.name,
  )
}

export const formatConstraintChip = (
  constraint: ConstraintRule & Pick<ConstraintInput, 'min' | 'max' | 'every' | 'hard'>,
  attributes: AttributeDef[],
  valueLists: ValueList[] = [],
): string => {
  const condition = formatConstraint(constraint, attributes, valueLists)
  const soft = constraint.hard ? '' : ' (soft)'
  return constraint.every
    ? `Every member: ${condition}${soft}`
    : `${condition}: ${formatBounds(constraint.min, constraint.max)}${soft}`
}

const isCount = (n: number | null): boolean => n === null || (Number.isInteger(n) && n >= 0)

// Mirrors the service's checks, so the form can explain a problem before sending it
export const validateConstraintInput = (input: ConstraintInput): string | null => {
  if (!input.attributeKey) return 'Choose an attribute.'
  if (input.operator === 'in' && input.values.length === 0) return 'Choose at least one value.'
  if (input.operator === 'inList' && !input.value) return 'Choose a list.'
  if (input.attributeKey !== TEAM_SIZE_KEY && input.operator !== 'in' && !input.value.trim())
    return 'Choose a value.'
  if (input.every) {
    if (input.attributeKey === TEAM_SIZE_KEY) return 'The team size has no "every member".'
    if (input.min !== null || input.max !== null) return 'Every member needs no minimum or maximum.'
  } else if (input.min === null && input.max === null) return 'Set a minimum, a maximum or both.'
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
