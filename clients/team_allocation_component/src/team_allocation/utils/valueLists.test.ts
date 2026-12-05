import { describe, expect, it } from 'vitest'
import { constraint } from '../pages/Matching/utils/testWorkspace'
import { listUsage } from './valueLists'

describe('listUsage', () => {
  const names = new Map([
    ['t1', 'Kepler'],
    ['t2', 'Hubble'],
  ])

  it('names each project once, sorted, with every project and deleted projects', () => {
    const constraints = [
      constraint('a', { operator: 'inList', value: 'l1', teamIds: ['t2', 't1'] }),
      constraint('b', { operator: 'inList', value: 'l1', teamIds: ['t1', 'gone'] }),
      constraint('c', { operator: 'inList', value: 'l1', teamIds: [] }),
      constraint('d', { operator: 'inList', value: 'l2', teamIds: ['t2'] }),
      constraint('e', { operator: 'eq', value: 'l1', teamIds: ['t2'] }),
    ]
    expect(listUsage('l1', constraints, names)).toEqual([
      'Hubble',
      'Kepler',
      'a deleted project',
      'every project',
    ])
    expect(listUsage('l3', constraints, names)).toEqual([])
  })
})
