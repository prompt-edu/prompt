import { describe, expect, it } from 'vitest'
import { isKnownLevel, levelLabel } from './level'

describe('levelLabel', () => {
  it('names the five levels from very bad to very good', () => {
    expect([1, 2, 3, 4, 5].map(levelLabel)).toEqual(['Very bad', 'Bad', 'OK', 'Good', 'Very good'])
  })

  it('calls anything else unknown', () => {
    expect(levelLabel(0)).toBe('Unknown')
    expect(levelLabel(6)).toBe('Unknown')
    expect(levelLabel(2.5)).toBe('Unknown')
    expect(isKnownLevel(Number.NaN)).toBe(false)
  })
})
