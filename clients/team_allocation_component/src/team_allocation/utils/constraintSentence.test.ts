import { describe, expect, it } from 'vitest'
import type { AttributeDef, ConstraintInput } from '../interfaces/matching'
import { TEAM_SIZE_KEY } from './constraintFormat'
import { constraintSentence } from './constraintSentence'

const ATTRIBUTES: AttributeDef[] = [
  {
    key: 'gender',
    label: 'Gender',
    type: 'category',
    source: 'profile',
    values: [{ value: 'female', label: 'Female', count: 3 }],
  },
  { key: 'level', label: 'Level', type: 'level', source: 'phase', values: [] },
]

const input = (overrides: Partial<ConstraintInput> = {}): ConstraintInput => ({
  teamIds: [],
  attributeKey: 'gender',
  operator: 'eq',
  values: [],
  every: false,
  value: 'female',
  min: 1,
  max: null,
  hard: true,
  weight: 10,
  origin: 'matching',
  active: true,
  ...overrides,
})

const sentence = (overrides: Partial<ConstraintInput>, subject = 'Every project') =>
  constraintSentence(input(overrides), ATTRIBUTES, subject)

describe('constraintSentence', () => {
  it('reads a hard rule as must and a soft one as should', () => {
    expect(sentence({})).toBe('Every project must have at least 1 student where Gender is Female.')
    expect(sentence({ hard: false }, 'Team Hubble')).toBe(
      'Team Hubble should have at least 1 student where Gender is Female.',
    )
  })

  it('names every combination of bounds', () => {
    expect(sentence({ min: 2, max: 4 })).toContain('have 2 to 4 students where')
    expect(sentence({ min: 2, max: 2 })).toContain('have exactly 2 students where')
    expect(sentence({ min: null, max: 1 })).toContain('have at most 1 student where')
    expect(sentence({ min: null, max: 0 })).toContain('have no students where')
  })

  it('leaves out the filter for the team size', () => {
    expect(sentence({ attributeKey: TEAM_SIZE_KEY, value: '', min: 3, max: 5 })).toBe(
      'Every project must have 3 to 5 students.',
    )
  })

  it('uses level labels for levels', () => {
    expect(sentence({ attributeKey: 'level', operator: 'gte', value: '4' })).toContain(
      'where Level at least',
    )
  })

  it('reads every member as a rule for all members', () => {
    expect(
      constraintSentence(input({ every: true, min: null, max: null }), ATTRIBUTES, 'Team Kepler'),
    ).toBe('Team Kepler must have only members where Gender is Female.')
  })

  it('is null while the rule is incomplete or invalid', () => {
    expect(sentence({ attributeKey: '' })).toBeNull()
    expect(sentence({ value: ' ' })).toBeNull()
    expect(sentence({ min: null, max: null })).toBeNull()
    expect(sentence({ min: 4, max: 2 })).toBeNull()
  })

  it('ignores an invalid weight, the form reports it on its own', () => {
    expect(sentence({ hard: false, weight: 0 })).not.toBeNull()
  })
})
