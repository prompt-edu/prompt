import { describe, expect, it } from 'vitest'
import type { AttributeDef } from '../interfaces/matching'
import { buildExampleCsv } from './teamCsv'

const attribute = (overrides: Partial<AttributeDef>): AttributeDef => ({
  key: 'device',
  label: 'Device',
  type: 'multi',
  source: 'phase',
  values: [{ value: 'MacBook', label: 'MacBook', count: 4 }],
  ...overrides,
})

describe('buildExampleCsv', () => {
  it('only has the project columns when the phase has nothing to constrain', () => {
    expect(buildExampleCsv([], [])).toBe(
      'name,description,min_size,max_size\n' +
        'Project A,"What the students build, in a few sentences.\nLine breaks are fine.",4,6\n' +
        'Project B,Only a name and a description,,\n',
    )
  })

  it('uses the study programs, the language question, a skill and a country list of the phase', () => {
    const csv = buildExampleCsv(
      [
        attribute({}),
        attribute({
          key: 'studyProgram',
          label: 'Study program',
          type: 'category',
          source: 'profile',
          values: [{ value: 'Informatics', label: 'Informatics', count: 3 }],
        }),
        attribute({
          key: 'answer:german',
          label: 'German, spoken',
          type: 'language',
          source: 'application',
          values: [
            { value: '2', label: 'A1/A2', count: 0 },
            { value: '4', label: 'B1/B2', count: 2 },
          ],
        }),
        attribute({ key: 'skill:1', label: 'Python', type: 'level', source: 'survey' }),
      ],
      [{ id: 'l1', name: 'Embargo', attributeKey: 'nationality', values: ['RU'] }],
    )
    const lines = csv.split('\n')
    expect(lines[0]).toBe(
      'name,description,min_size,max_size,~study_program,"question:German, spoken","question:German, spoken count",~skills,country_list',
    )
    expect(lines[lines.length - 3]).toBe(
      'Line breaks are fine.",4,6,Informatics,B1/B2,2+,Python (Good),Embargo',
    )
    expect(lines[lines.length - 2]).toBe('Project B,Only a name and a description,,,,,,,')
  })

  it('skips a study program attribute without values', () => {
    const csv = buildExampleCsv(
      [attribute({ key: 'studyProgram', type: 'category', source: 'profile', values: [] })],
      [],
    )
    expect(csv.split('\n')[0]).toBe('name,description,min_size,max_size')
  })
})
