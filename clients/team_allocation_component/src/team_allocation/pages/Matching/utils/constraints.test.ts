import { describe, expect, it } from 'vitest'
import {
  attributeIndex,
  boundsLabel,
  countLabel,
  evaluateTeam,
  isNeededHere,
  memberRuleStatus,
  type Rule,
  ruleLabel,
  rulesForTeam,
  studentMatches,
} from './constraints'
import { constraint, student, team } from './testWorkspace'

const rule = (extra: Partial<Rule>): Rule => ({
  id: 'r',
  attributeKey: 'device',
  operator: 'eq',
  value: 'MacBook',
  min: null,
  max: null,
  hard: true,
  weight: 50,
  origin: 'matching',
  ...extra,
})

describe('studentMatches', () => {
  const mac = student('a', { device: ['IPhone', 'MacBook'], level: ['4'], semester: ['x'] })
  const none = student('b', {})

  it('counts everyone for the team size', () => {
    expect(studentMatches(none, rule({ attributeKey: 'teamSize' }))).toBe(true)
  })

  it('matches eq on any value and neq on none of them', () => {
    expect(studentMatches(mac, rule({}))).toBe(true)
    expect(studentMatches(none, rule({}))).toBe(false)
    expect(studentMatches(mac, rule({ operator: 'neq' }))).toBe(false)
    expect(studentMatches(none, rule({ operator: 'neq' }))).toBe(true)
  })

  it('compares the first value as a number and never matches a missing or broken one', () => {
    const gte = rule({ attributeKey: 'level', operator: 'gte', value: '4' })
    const lte = rule({ attributeKey: 'level', operator: 'lte', value: '3' })
    expect(studentMatches(mac, gte)).toBe(true)
    expect(studentMatches(mac, lte)).toBe(false)
    expect(studentMatches(none, gte)).toBe(false)
    expect(studentMatches(none, lte)).toBe(false)
    expect(
      studentMatches(mac, rule({ attributeKey: 'semester', operator: 'lte', value: '9' })),
    ).toBe(false)
    expect(studentMatches(student('c', { level: [''] }), lte)).toBe(false)
    expect(studentMatches(student('c', { level: ['  '] }), lte)).toBe(false)
    expect(studentMatches(student('c', { level: [' 2 '] }), lte)).toBe(true)
  })
})

describe('rulesForTeam', () => {
  it('adds the team size as a hard rule and keeps active constraints that apply', () => {
    const rules = rulesForTeam(team('t1', 5, 7), [
      constraint('all'),
      constraint('mine', { teamIds: ['t1'] }),
      constraint('other', { teamIds: ['t2'] }),
      constraint('off', { active: false }),
    ])
    expect(rules.map((r) => r.id)).toEqual([null, 'all', 'mine'])
    expect(rules[0]).toMatchObject({ attributeKey: 'teamSize', min: 5, max: 7, hard: true })
  })

  it('has no size rule when the team has no size', () => {
    expect(rulesForTeam(team('t1'), [])).toEqual([])
  })
})

describe('evaluateTeam', () => {
  const members = [student('a', { gender: ['female'] }), student('b', { gender: ['male'] })]

  it('reports open, violated and met rules with hard and soft counts', () => {
    const evaluation = evaluateTeam(
      [
        rule({ id: null, attributeKey: 'teamSize', min: 3, max: 4 }),
        rule({ id: 'f', attributeKey: 'gender', value: 'female', min: 1, hard: false }),
        rule({ id: 'm', attributeKey: 'gender', value: 'male', max: 0, hard: false }),
      ],
      members,
    )
    expect(evaluation.results.map((r) => [r.count, r.state])).toEqual([
      [2, 'open'],
      [1, 'ok'],
      [1, 'violated'],
    ])
    expect(evaluation).toMatchObject({ hardOpen: 1, softOpen: 1, severity: 'hard' })
    expect([evaluation.minSize, evaluation.maxSize]).toEqual([3, 4])
  })

  it('is ok without rules', () => {
    expect(evaluateTeam([], members).severity).toBe('ok')
  })
})

describe('isNeededHere and memberRuleStatus', () => {
  const female = student('a', { gender: ['female'] })
  const met = evaluateTeam([rule({ attributeKey: 'gender', value: 'female', min: 1 })], [female])
    .results[0]

  it('flags a student whose leaving breaks a met minimum', () => {
    expect(isNeededHere(female, met)).toBe(true)
    expect(memberRuleStatus(female, met)).toEqual({ tone: 'info', text: 'needed here' })
  })

  it('does not flag a student who does not count or a spare one', () => {
    expect(isNeededHere(student('b', {}), met)).toBe(false)
    const spare = { ...met, count: 2 }
    expect(isNeededHere(female, spare)).toBe(false)
    expect(memberRuleStatus(female, spare)).toEqual({ tone: 'ok', text: '2 of min 1' })
  })
})

describe('labels', () => {
  const attributes = attributeIndex([
    {
      key: 'level',
      label: 'Level',
      type: 'level',
      source: 'phase',
      values: [{ value: '4', label: 'Good', count: 3 }],
    },
  ])

  it('names rules with attribute and value labels', () => {
    expect(
      ruleLabel(rule({ attributeKey: 'level', operator: 'gte', value: '4' }), attributes),
    ).toBe('Level at least Good')
    expect(ruleLabel(rule({ attributeKey: 'teamSize' }), attributes)).toBe('Team size')
  })

  it('formats bounds with hyphens', () => {
    expect(boundsLabel({ min: 2, max: 4 })).toBe('2-4')
    expect(boundsLabel({ min: 2, max: null })).toBe('min 2')
    expect(boundsLabel({ min: null, max: 1 })).toBe('max 1')
  })

  it('counts against the bound that is missed', () => {
    expect(countLabel({ rule: rule({ min: 2 }), count: 1, state: 'open' })).toBe('1/2')
    expect(countLabel({ rule: rule({ max: 3 }), count: 4, state: 'violated' })).toBe('4/max 3')
  })
})
