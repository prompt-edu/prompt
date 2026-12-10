import { describe, expect, it } from 'vitest'
import type { MatchingConfigInput } from '../interfaces/matching'
import { validateMatchingConfig, withValidHiddenFields } from './configValidation'

const config = (overrides: Partial<MatchingConfigInput> = {}): MatchingConfigInput => ({
  surveyEnabled: true,
  preferenceMode: 'top_k',
  topK: 3,
  skillsEnabled: true,
  preferenceWeight: 60,
  constraintWeight: 60,
  waitlistAllowed: false,
  seatPriority: 'level',
  showWaitlistPosition: true,
  levelSource: 'assessment',
  cardAttributes: ['studyProgram', 'semester'],
  timeLimitSeconds: 20,
  publishMail: { subject: 'Your team', content: '<p>Hi</p>' },
  changeMail: { subject: 'Your team changed', content: '<p>Hi</p>' },
  ...overrides,
})

describe('validateMatchingConfig', () => {
  it('accepts the defaults and the bounds of every range', () => {
    expect(validateMatchingConfig(config())).toBeNull()
    expect(
      validateMatchingConfig(
        config({ topK: 1, preferenceWeight: 0, constraintWeight: 100, timeLimitSeconds: 300 }),
      ),
    ).toBeNull()
  })

  it('rejects an empty or out of range number', () => {
    expect(validateMatchingConfig(config({ topK: 0 }))).toBe(
      'The number of ranked teams must be at least 1.',
    )
    expect(validateMatchingConfig(config({ topK: 2_147_483_648 }))).toBe(
      'The number of ranked teams must be at least 1.',
    )
    expect(validateMatchingConfig(config({ preferenceWeight: Number.NaN }))).toBe(
      'The weights must be whole numbers between 0 and 100.',
    )
    expect(validateMatchingConfig(config({ constraintWeight: 101 }))).toBe(
      'The weights must be whole numbers between 0 and 100.',
    )
    expect(validateMatchingConfig(config({ timeLimitSeconds: 0 }))).toBe(
      'The time limit must be between 1 and 300 seconds.',
    )
  })

  it('ignores fields the current mode hides', () => {
    expect(validateMatchingConfig(config({ preferenceMode: 'all', topK: Number.NaN }))).toBeNull()
    expect(
      validateMatchingConfig(config({ preferenceMode: 'none', preferenceWeight: Number.NaN })),
    ).toBeNull()
    expect(
      validateMatchingConfig(
        config({ surveyEnabled: false, topK: 0, preferenceWeight: Number.NaN }),
      ),
    ).toBeNull()
  })

  it('allows at most two card attributes', () => {
    expect(validateMatchingConfig(config({ cardAttributes: ['a', 'b', 'c'] }))).toBe(
      'Pick at most two card attributes.',
    )
  })
})

describe('withValidHiddenFields', () => {
  it('sends the saved value for an invalid hidden field and keeps everything else', () => {
    const saved = config()
    expect(
      withValidHiddenFields(
        config({ surveyEnabled: false, topK: Number.NaN, preferenceWeight: Number.NaN }),
        saved,
      ),
    ).toEqual(config({ surveyEnabled: false }))
    expect(withValidHiddenFields(config({ preferenceMode: 'all', topK: 5 }), saved).topK).toBe(5)
    expect(withValidHiddenFields(config({ topK: Number.NaN }), saved).topK).toBeNaN()
  })
})
