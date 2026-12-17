import { describe, expect, it } from 'vitest'
import { plural } from './plural'

describe('plural', () => {
  it('adds an s to every count but one', () => {
    expect(plural(0, 'student')).toBe('0 students')
    expect(plural(1, 'student')).toBe('1 student')
    expect(plural(2, 'locked student')).toBe('2 locked students')
  })
})
