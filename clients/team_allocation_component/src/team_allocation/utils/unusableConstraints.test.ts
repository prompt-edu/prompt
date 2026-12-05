import { describe, expect, it } from 'vitest'
import type { ConstraintInput } from '../interfaces/matching'
import { unusableConstraintCounts } from './unusableConstraints'

const constraint = (
  attributeKey: string,
  change: Partial<ConstraintInput> = {},
): ConstraintInput => ({
  teamIds: [],
  attributeKey,
  operator: 'gte',
  values: [],
  every: false,
  value: '4',
  min: 1,
  max: null,
  hard: true,
  weight: 50,
  origin: 'project',
  active: true,
  ...change,
})

const constraints = [
  constraint('skill:swift'),
  constraint('skill:design', { active: false }),
  constraint('skill:go', { min: null, max: 2 }),
  constraint('level'),
  constraint('gender', { operator: 'eq', value: 'female' }),
]

describe('unusableConstraintCounts', () => {
  it('finds nothing when the settings collect skills and a level', () => {
    expect(
      unusableConstraintCounts(constraints, {
        surveyEnabled: true,
        skillsEnabled: true,
        levelSource: 'assessment',
      }),
    ).toEqual({ skills: 0, level: 0 })
  })

  it('counts active skill minimums once the survey or the skills are off', () => {
    const settings = { skillsEnabled: true, levelSource: 'assessment' as const }
    expect(
      unusableConstraintCounts(constraints, { ...settings, surveyEnabled: false }).skills,
    ).toBe(1)
    expect(
      unusableConstraintCounts(constraints, {
        ...settings,
        surveyEnabled: true,
        skillsEnabled: false,
      }).skills,
    ).toBe(1)
  })

  it('counts level minimums without a level source', () => {
    expect(
      unusableConstraintCounts(constraints, {
        surveyEnabled: true,
        skillsEnabled: true,
        levelSource: 'none',
      }).level,
    ).toBe(1)
  })
})
