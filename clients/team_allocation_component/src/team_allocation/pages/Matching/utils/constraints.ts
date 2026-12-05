import type {
  AttributeDef,
  Constraint,
  ConstraintInput,
  ConstraintOperator,
  MatchingStudent,
  MatchingTeam,
  ValueList,
} from '../../../interfaces/matching'
import { conditionText } from '../../../utils/constraintFormat'

export const TEAM_SIZE_KEY = 'teamSize'

/** A constraint as it is evaluated for one team. `id` is null for the team's own size. */
export interface Rule {
  id: string | null
  attributeKey: string
  operator: ConstraintOperator
  value: string
  /** The values of in, or the list's values for inList. */
  values: string[]
  listName: string | null
  /** Counts the members that do not match, with min null and max 0. */
  every: boolean
  min: number | null
  max: number | null
  hard: boolean
  weight: number
  origin: 'project' | 'matching'
}

type MatchRule = Pick<Rule, 'attributeKey' | 'operator' | 'value' | 'values' | 'every'>

/** open: fewer matching members than the minimum, violated: more than the maximum. */
export type RuleState = 'ok' | 'open' | 'violated'

export interface RuleResult {
  rule: Rule
  count: number
  state: RuleState
}

export type TeamSeverity = 'ok' | 'soft' | 'hard'

export interface TeamEvaluation {
  results: RuleResult[]
  hardOpen: number
  softOpen: number
  severity: TeamSeverity
  /** Combined bounds of every size rule of the team, for the column header. */
  minSize: number | null
  maxSize: number | null
}

export const ruleKey = (rule: Pick<Rule, 'id'>): string => rule.id ?? 'team-size'

const asNumber = (raw: string | undefined): number | null => {
  if (raw === undefined || raw.trim() === '') return null
  const value = Number(raw)
  return Number.isFinite(value) ? value : null
}

/** Mirrors engine.Matches: whether a student matches the rule's condition. */
export const studentMatches = (
  student: Pick<MatchingStudent, 'attributes'>,
  rule: MatchRule,
): boolean => {
  if (rule.attributeKey === TEAM_SIZE_KEY) return true
  const values = student.attributes[rule.attributeKey] ?? []
  if (rule.every && values.length === 0) return false
  switch (rule.operator) {
    case 'eq':
      return values.includes(rule.value)
    case 'neq':
      return !values.includes(rule.value)
    case 'in':
    case 'inList':
      return values.some((value) => rule.values.includes(value))
    case 'gte':
    case 'lte': {
      const actual = asNumber(values[0])
      const bound = asNumber(rule.value)
      if (actual === null || bound === null) return false
      return rule.operator === 'gte' ? actual >= bound : actual <= bound
    }
  }
}

/** Whether a student counts toward the bounds: an every rule counts the members that do not match. */
export const countsToward = (
  student: Pick<MatchingStudent, 'attributes'>,
  rule: MatchRule,
): boolean => studentMatches(student, rule) !== rule.every

export const isSatisfied = (rule: Pick<Rule, 'min' | 'max'>, count: number): boolean =>
  (rule.min === null || count >= rule.min) && (rule.max === null || count <= rule.max)

/** Resolves the list of an inList constraint, like the service does before a run. */
export const toRule = (
  constraint: ConstraintInput & { id?: string },
  valueLists: ValueList[] = [],
): Rule => {
  const list =
    constraint.operator === 'inList'
      ? valueLists.find((candidate) => candidate.id === constraint.value)
      : undefined
  return {
    id: constraint.id ?? null,
    attributeKey: constraint.attributeKey,
    operator: constraint.operator,
    value: constraint.value,
    values: constraint.operator === 'inList' ? (list?.values ?? []) : constraint.values,
    listName: list?.name ?? null,
    every: constraint.every,
    min: constraint.every ? null : constraint.min,
    max: constraint.every ? 0 : constraint.max,
    hard: constraint.hard,
    weight: constraint.weight,
    origin: constraint.origin,
  }
}

/** The team's own size as an implicit hard constraint, or null when it has none. */
export const teamSizeRule = (team: MatchingTeam): Rule | null =>
  team.minSize === null && team.maxSize === null
    ? null
    : {
        id: null,
        attributeKey: TEAM_SIZE_KEY,
        operator: 'eq',
        value: '',
        values: [],
        listName: null,
        every: false,
        min: team.minSize,
        max: team.maxSize,
        hard: true,
        weight: 100,
        origin: 'project',
      }

export const appliesTo = (constraint: Constraint, teamId: string): boolean =>
  constraint.active && (constraint.teamIds.length === 0 || constraint.teamIds.includes(teamId))

export const rulesForTeam = (
  team: MatchingTeam,
  constraints: Constraint[],
  valueLists: ValueList[] = [],
): Rule[] => {
  const size = teamSizeRule(team)
  const rules = constraints.filter((c) => appliesTo(c, team.id)).map((c) => toRule(c, valueLists))
  return size ? [size, ...rules] : rules
}

export const evaluateTeam = (
  rules: Rule[],
  members: Pick<MatchingStudent, 'attributes'>[],
): TeamEvaluation => {
  let hardOpen = 0
  let softOpen = 0
  let minSize: number | null = null
  let maxSize: number | null = null
  const results = rules.map((rule): RuleResult => {
    const count = members.filter((member) => countsToward(member, rule)).length
    const state: RuleState =
      rule.min !== null && count < rule.min
        ? 'open'
        : rule.max !== null && count > rule.max
          ? 'violated'
          : 'ok'
    if (state !== 'ok') {
      if (rule.hard) hardOpen += 1
      else softOpen += 1
    }
    // Only hard bounds limit seats: the engine may break a soft size rule
    if (rule.attributeKey === TEAM_SIZE_KEY && rule.hard) {
      if (rule.min !== null) minSize = Math.max(minSize ?? 0, rule.min)
      if (rule.max !== null) maxSize = Math.min(maxSize ?? rule.max, rule.max)
    }
    return { rule, count, state }
  })
  return {
    results,
    hardOpen,
    softOpen,
    severity: hardOpen ? 'hard' : softOpen ? 'soft' : 'ok',
    minSize,
    maxSize,
  }
}

/** The constraint holds now and breaks if this student leaves the team. */
export const isNeededHere = (
  student: Pick<MatchingStudent, 'attributes'>,
  result: RuleResult,
): boolean =>
  result.state === 'ok' &&
  result.rule.min !== null &&
  result.count - 1 < result.rule.min &&
  studentMatches(student, result.rule)

export type AttributeIndex = Map<string, AttributeDef>

export const attributeIndex = (attributes: AttributeDef[]): AttributeIndex =>
  new Map(attributes.map((attribute) => [attribute.key, attribute]))

export const valueLabel = (attributes: AttributeIndex, key: string, value: string): string =>
  attributes.get(key)?.values.find((v) => v.value === value)?.label ?? value

type LabelRule = Pick<Rule, 'attributeKey' | 'operator' | 'value' | 'values' | 'listName' | 'every'>

export const ruleLabel = (rule: LabelRule, attributes: AttributeIndex): string => {
  if (rule.attributeKey === TEAM_SIZE_KEY) return 'Team size'
  const attribute = attributes.get(rule.attributeKey)
  const condition = conditionText(
    attribute?.label ?? rule.attributeKey,
    attribute,
    rule,
    rule.listName ?? undefined,
  )
  return rule.every ? `Every member: ${condition}` : condition
}

const shortCondition = (rule: LabelRule, attributes: AttributeIndex): string => {
  const label = (value: string) => valueLabel(attributes, rule.attributeKey, value)
  switch (rule.operator) {
    case 'eq':
      return label(rule.value)
    case 'neq':
      return `not ${label(rule.value)}`
    case 'gte':
      return `${label(rule.value)}+`
    case 'lte':
      return `up to ${label(rule.value)}`
    case 'in':
      return rule.values.map(label).join('/')
    case 'inList':
      return rule.listName ?? 'deleted list'
  }
}

export const ruleShortLabel = (rule: LabelRule, attributes: AttributeIndex): string => {
  if (rule.attributeKey === TEAM_SIZE_KEY) return 'Size'
  const condition = shortCondition(rule, attributes)
  return rule.every ? `all ${condition}` : condition
}

export const boundsLabel = (rule: Pick<Rule, 'min' | 'max'>): string => {
  if (rule.min !== null && rule.max !== null) {
    return rule.min === rule.max ? `exactly ${rule.min}` : `${rule.min}-${rule.max}`
  }
  if (rule.min !== null) return `min ${rule.min}`
  if (rule.max !== null) return `max ${rule.max}`
  return 'no bounds'
}

/** "1/2" for a missing minimum, "4/max 3" for an exceeded maximum, "2 not" for an every rule. */
export const countLabel = (result: RuleResult): string =>
  result.rule.every
    ? `${result.count} not`
    : `${result.count}/${result.state === 'open' ? result.rule.min : `max ${result.rule.max}`}`

/** "Female 1/2" for a missing minimum, "MacBook 4/max 3" for an exceeded maximum. */
export const openChipLabel = (result: RuleResult, attributes: AttributeIndex): string =>
  `${ruleShortLabel(result.rule, attributes)} ${countLabel(result)}`

/** Status text of a rule from the view of one member, for the card popover. */
export const memberRuleStatus = (
  student: Pick<MatchingStudent, 'attributes'>,
  result: RuleResult,
): { tone: 'ok' | 'info' | 'soft' | 'hard'; text: string } => {
  const { rule, count, state } = result
  if (rule.every) {
    if (state === 'violated')
      return { tone: rule.hard ? 'hard' : 'soft', text: `${count} do not match` }
    return { tone: 'ok', text: 'every member matches' }
  }
  if (state === 'open')
    return { tone: rule.hard ? 'hard' : 'soft', text: `${count} of min ${rule.min}` }
  if (state === 'violated') {
    return { tone: rule.hard ? 'hard' : 'soft', text: `${count}, max ${rule.max}` }
  }
  if (isNeededHere(student, result)) return { tone: 'info', text: 'needed here' }
  return {
    tone: 'ok',
    text: rule.min !== null ? `${count} of min ${rule.min}` : `${count} of max ${rule.max}`,
  }
}
