import { describe, expect, it } from 'vitest'
import {
  attributeIndex,
  boundsLabel,
  countLabel,
  countsToward,
  evaluateTeam,
  isNeededHere,
  memberRuleStatus,
  type Rule,
  ruleLabel,
  rulesForTeam,
  studentMatches,
  toRule,
} from './constraints'
import { constraint, student, team } from './testWorkspace'

const rule = (extra: Partial<Rule>): Rule => ({
  id: 'r',
  attributeKey: 'device',
  operator: 'eq',
  value: 'MacBook',
  values: [],
  listName: null,
  every: false,
  min: null,
  max: null,
  hard: true,
  weight: 50,
  origin: 'matching',
  ...extra,
})

describe('one of, lists and every member', () => {
  const germany = student('de', { nationality: ['DE'], german: ['4'] })
  const france = student('fr', { nationality: ['FR'], german: ['2'] })
  const unknown = student('x', { nationality: [], german: [] })
  const embargo = {
    id: 'list-1',
    name: 'Embargo',
    attributeKey: 'nationality' as const,
    values: ['FR', 'IT'],
  }

  it('matches in on any of the values', () => {
    const inRule = rule({ attributeKey: 'nationality', operator: 'in', values: ['DE', 'AT'] })
    expect(studentMatches(germany, inRule)).toBe(true)
    expect(studentMatches(france, inRule)).toBe(false)
    expect(studentMatches(unknown, inRule)).toBe(false)
  })

  it('resolves an inList constraint to the values of its list, a deleted list to none', () => {
    const fromList = toRule(
      constraint('c', {
        attributeKey: 'nationality',
        operator: 'inList',
        value: 'list-1',
        min: null,
        max: 0,
      }),
      [embargo],
    )
    expect(fromList).toMatchObject({ values: ['FR', 'IT'], listName: 'Embargo', max: 0 })
    expect(studentMatches(france, fromList)).toBe(true)
    expect(studentMatches(germany, fromList)).toBe(false)
    // A student without a nationality is not on the list, so a project may take them
    expect(studentMatches(unknown, fromList)).toBe(false)

    const deleted = toRule(constraint('c', { operator: 'inList', value: 'gone' }), [embargo])
    expect(deleted).toMatchObject({ values: [], listName: null })
  })

  it('counts the members that do not match an every rule, a missing value included', () => {
    const every = toRule(
      constraint('c', { attributeKey: 'german', operator: 'gte', value: '3', every: true, min: 2 }),
    )
    expect(every).toMatchObject({ min: null, max: 0, every: true })
    expect(countsToward(germany, every)).toBe(false)
    expect(countsToward(france, every)).toBe(true)
    expect(countsToward(unknown, every)).toBe(true)

    const evaluation = evaluateTeam([every], [germany, france, unknown])
    expect(evaluation.results[0]).toMatchObject({ count: 2, state: 'violated' })
    expect(evaluation.hardOpen).toBe(0)
    expect(evaluation.softOpen).toBe(1)
    expect(countLabel(evaluation.results[0])).toBe('2 not')
    expect(memberRuleStatus(germany, evaluation.results[0]).text).toBe('2 do not match')
    expect(evaluateTeam([every], [germany]).results[0].state).toBe('ok')
  })

  it('labels the new rules', () => {
    const attributes = attributeIndex([
      {
        key: 'nationality',
        label: 'Nationality',
        type: 'category',
        source: 'profile',
        values: [
          { value: 'DE', label: 'Germany', count: 1 },
          { value: 'AT', label: 'Austria', count: 1 },
        ],
      },
    ])
    expect(
      ruleLabel(
        rule({ attributeKey: 'nationality', operator: 'in', values: ['DE', 'AT'] }),
        attributes,
      ),
    ).toBe('Nationality is one of Germany, Austria')
    expect(
      ruleLabel(
        rule({ attributeKey: 'nationality', operator: 'inList', value: 'l', listName: 'Embargo' }),
        attributes,
      ),
    ).toBe('Nationality is in list Embargo')
    expect(
      ruleLabel(
        rule({ attributeKey: 'nationality', operator: 'eq', value: 'DE', every: true }),
        attributes,
      ),
    ).toBe('Every member: Nationality is Germany')
  })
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
