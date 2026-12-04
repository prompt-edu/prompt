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
  it('only has the size columns when the phase has no attributes', () => {
    expect(buildExampleCsv([])).toBe('name,minSize,maxSize\nProject A,5,7\nProject B,4,6\n')
  })

  it('adds a hard and a soft constraint column from the attributes of the phase', () => {
    const csv = buildExampleCsv([
      attribute({
        key: 'gender',
        type: 'category',
        values: [{ value: 'female', label: 'Female', count: 1 }],
      }),
      attribute({}),
      attribute({
        key: 'level',
        label: 'Level',
        type: 'level',
        values: [{ value: '4', label: 'Good', count: 2 }],
      }),
    ])
    expect(csv.split('\n')).toEqual([
      'name,minSize,maxSize,device=MacBook,~level>=4',
      'Project A,5,7,2-,1-',
      'Project B,4,6,1-2,',
      '',
    ])
  })

  it('skips attributes without values and quotes values the format would break on', () => {
    const csv = buildExampleCsv([
      attribute({ key: 'device', values: [] }),
      attribute({
        key: 'answer:q1',
        type: 'multi',
        values: [{ value: 'Yes, "really"', label: 'Yes', count: 1 }],
      }),
    ])
    expect(csv.split('\n')[0]).toBe('name,minSize,maxSize,"answer:q1=Yes, ""really"""')
  })
})
