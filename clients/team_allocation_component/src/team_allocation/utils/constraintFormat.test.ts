import { describe, expect, it } from 'vitest'
import type { AttributeDef, ConstraintInput } from '../interfaces/matching'
import {
  attributeValueLabel,
  formatBounds,
  formatConstraint,
  formatConstraintChip,
  formatTeamSize,
  operatorsFor,
  TEAM_SIZE_KEY,
  validateConstraintInput,
  validateTeamSize,
} from './constraintFormat'

const ATTRIBUTES: AttributeDef[] = [
  {
    key: 'device',
    label: 'Device',
    type: 'multi',
    source: 'phase',
    values: [{ value: 'MacBook', label: 'MacBook', count: 12 }],
  },
  { key: 'level', label: 'Level', type: 'level', source: 'phase', values: [] },
  {
    key: 'gender',
    label: 'Gender',
    type: 'category',
    source: 'profile',
    values: [{ value: 'female', label: 'Female', count: 3 }],
  },
]

const input = (overrides: Partial<ConstraintInput> = {}): ConstraintInput => ({
  teamIds: ['team-1'],
  attributeKey: 'device',
  operator: 'eq',
  value: 'MacBook',
  min: 2,
  max: null,
  hard: true,
  weight: 10,
  origin: 'project',
  active: true,
  ...overrides,
})

describe('formatBounds', () => {
  it('names every combination of bounds', () => {
    expect(formatBounds(2, 4)).toBe('2-4')
    expect(formatBounds(3, 3)).toBe('exactly 3')
    expect(formatBounds(2, null)).toBe('min 2')
    expect(formatBounds(null, 5)).toBe('max 5')
    expect(formatBounds(null, null)).toBe('any')
    expect(formatBounds(0, null)).toBe('min 0')
  })

  it('names a team without a size', () => {
    expect(formatTeamSize({ minSize: null, maxSize: null })).toBe('No size')
    expect(formatTeamSize({ minSize: 5, maxSize: 7 })).toBe('5-7')
  })
})

describe('formatConstraint', () => {
  it('uses the attribute and value labels of the catalog', () => {
    expect(formatConstraint(input({ attributeKey: 'gender', value: 'female' }), ATTRIBUTES)).toBe(
      'Gender is Female',
    )
    expect(formatConstraint(input({ operator: 'neq' }), ATTRIBUTES)).toBe('Device is not MacBook')
  })

  it('names levels by their score level', () => {
    expect(
      formatConstraint(input({ attributeKey: 'level', operator: 'gte', value: '4' }), ATTRIBUTES),
    ).toBe('Level at least Good')
  })

  it('names the team size without operator and value', () => {
    expect(formatConstraint(input({ attributeKey: TEAM_SIZE_KEY, value: '' }), ATTRIBUTES)).toBe(
      'Team size',
    )
  })

  it('marks attributes the catalog no longer has and keeps their raw value', () => {
    expect(formatConstraint(input({ attributeKey: 'answer:q1', value: 'Yes' }), ATTRIBUTES)).toBe(
      'Unknown attribute (answer:q1) is Yes',
    )
    expect(attributeValueLabel(undefined, 'x')).toBe('x')
  })

  it('adds the bounds and marks soft constraints on a chip', () => {
    expect(formatConstraintChip(input(), ATTRIBUTES)).toBe('Device is MacBook: min 2')
    expect(formatConstraintChip(input({ hard: false, max: 3 }), ATTRIBUTES)).toBe(
      'Device is MacBook: 2-3 (soft)',
    )
  })
})

describe('operatorsFor', () => {
  it('offers comparisons only for ordered attributes', () => {
    expect(operatorsFor(ATTRIBUTES[1])).toEqual(['eq', 'neq', 'gte', 'lte'])
    expect(operatorsFor(ATTRIBUTES[0])).toEqual(['eq', 'neq'])
    expect(operatorsFor(undefined)).toEqual(['eq', 'neq'])
  })
})

describe('validateConstraintInput', () => {
  it('accepts a complete constraint and a team size without a value', () => {
    expect(validateConstraintInput(input())).toBeNull()
    expect(validateConstraintInput(input({ attributeKey: TEAM_SIZE_KEY, value: '' }))).toBeNull()
  })

  it('names what is missing or wrong', () => {
    expect(validateConstraintInput(input({ attributeKey: '' }))).toBe('Choose an attribute.')
    expect(validateConstraintInput(input({ value: ' ' }))).toBe('Choose a value.')
    expect(validateConstraintInput(input({ min: null, max: null }))).toBe(
      'Set a minimum, a maximum or both.',
    )
    expect(validateConstraintInput(input({ min: -1 }))).toBe('Counts must be whole numbers from 0.')
    expect(validateConstraintInput(input({ min: 4, max: 2 }))).toBe(
      'The minimum must not be larger than the maximum.',
    )
  })

  it('checks the weight of soft constraints only', () => {
    expect(validateConstraintInput(input({ hard: false, weight: 0 }))).toBe(
      'The weight must be between 1 and 100.',
    )
    expect(validateConstraintInput(input({ hard: true, weight: 0 }))).toBeNull()
  })
})

describe('validateTeamSize', () => {
  it('accepts empty, open and closed sizes', () => {
    expect(validateTeamSize(null, null)).toBeNull()
    expect(validateTeamSize(0, null)).toBeNull()
    expect(validateTeamSize(null, 1)).toBeNull()
    expect(validateTeamSize(5, 5)).toBeNull()
  })

  it('rejects sizes the service would reject', () => {
    expect(validateTeamSize(-1, null)).toBe('The minimum size must be a whole number from 0.')
    expect(validateTeamSize(null, 0)).toBe('The maximum size must be a whole number from 1.')
    expect(validateTeamSize(1.5, null)).toBe('The minimum size must be a whole number from 0.')
    expect(validateTeamSize(6, 4)).toBe(
      'The minimum size must not be larger than the maximum size.',
    )
  })
})
