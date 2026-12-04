import { QueryClient } from '@tanstack/react-query'
import { beforeEach, describe, expect, it } from 'vitest'

import { teamAllocationCache } from './events'
import { teamAllocationKeys } from './keys'

const PHASE = 'phase-1'
const OTHER_PHASE = 'phase-2'

let queryClient: QueryClient

const seed = (...keys: readonly (readonly unknown[])[]): void => {
  for (const key of keys) {
    queryClient.setQueryData(key, 'seeded')
  }
}

const isInvalidated = (key: readonly unknown[]): boolean =>
  queryClient.getQueryState(key)?.isInvalidated === true

const expectInvalidated = (keys: readonly (readonly unknown[])[], expected: boolean): void => {
  for (const key of keys) {
    expect(isInvalidated(key), JSON.stringify(key)).toBe(expected)
  }
}

beforeEach(() => {
  queryClient = new QueryClient()
})

describe('teamsChanged', () => {
  it('invalidates the teams, the allocations, the constraints and everything the survey derives', () => {
    const keys = [
      teamAllocationKeys.teams(PHASE),
      teamAllocationKeys.allocations(PHASE),
      teamAllocationKeys.matching.constraints(PHASE),
      teamAllocationKeys.matching.workspace(PHASE),
      teamAllocationKeys.survey.form(PHASE),
      teamAllocationKeys.survey.statistics(PHASE),
      teamAllocationKeys.config(PHASE),
    ]
    seed(...keys)

    teamAllocationCache.teamsChanged(queryClient, PHASE)

    expectInvalidated(keys, true)
  })

  it('leaves the skills, the timeframe and another phase alone', () => {
    const keys = [
      teamAllocationKeys.skills(PHASE),
      teamAllocationKeys.survey.timeframe(PHASE),
      teamAllocationKeys.teams(OTHER_PHASE),
    ]
    seed(...keys)

    teamAllocationCache.teamsChanged(queryClient, PHASE)

    expectInvalidated(keys, false)
  })
})

describe('skillsChanged', () => {
  it('invalidates the skills, the attributes and everything the survey derives', () => {
    const keys = [
      teamAllocationKeys.skills(PHASE),
      teamAllocationKeys.matching.attributes(PHASE),
      teamAllocationKeys.matching.workspace(PHASE),
      teamAllocationKeys.survey.form(PHASE),
      teamAllocationKeys.survey.statistics(PHASE),
      teamAllocationKeys.config(PHASE),
    ]
    seed(...keys)

    teamAllocationCache.skillsChanged(queryClient, PHASE)

    expectInvalidated(keys, true)
  })

  it('leaves the teams and the allocations alone', () => {
    const keys = [teamAllocationKeys.teams(PHASE), teamAllocationKeys.allocations(PHASE)]
    seed(...keys)

    teamAllocationCache.skillsChanged(queryClient, PHASE)

    expectInvalidated(keys, false)
  })
})

describe('surveyTimeframeChanged', () => {
  it('invalidates the timeframe, the survey form carrying the deadline, and the config', () => {
    seed(
      teamAllocationKeys.survey.timeframe(PHASE),
      teamAllocationKeys.survey.form(PHASE),
      teamAllocationKeys.config(PHASE),
      teamAllocationKeys.survey.statistics(PHASE),
    )

    teamAllocationCache.surveyTimeframeChanged(queryClient, PHASE)

    expect(isInvalidated(teamAllocationKeys.survey.timeframe(PHASE))).toBe(true)
    expect(isInvalidated(teamAllocationKeys.survey.form(PHASE))).toBe(true)
    expect(isInvalidated(teamAllocationKeys.config(PHASE))).toBe(true)
    expect(isInvalidated(teamAllocationKeys.survey.statistics(PHASE))).toBe(false)
  })
})

describe('tutorsImported', () => {
  it('invalidates the teams and the tutor list, which carry the tutors', () => {
    const keys = [teamAllocationKeys.teams(PHASE), teamAllocationKeys.tutors(PHASE)]
    seed(...keys)

    teamAllocationCache.tutorsImported(queryClient, PHASE)

    expectInvalidated(keys, true)
  })

  it('leaves the allocations and the survey alone', () => {
    const keys = [teamAllocationKeys.allocations(PHASE), teamAllocationKeys.survey.form(PHASE)]
    seed(...keys)

    teamAllocationCache.tutorsImported(queryClient, PHASE)

    expectInvalidated(keys, false)
  })
})

describe('mySurveyResponseSubmitted', () => {
  it('invalidates my response of this phase only', () => {
    seed(
      teamAllocationKeys.survey.myResponse(PHASE),
      teamAllocationKeys.survey.myResponse(OTHER_PHASE),
      teamAllocationKeys.survey.form(PHASE),
    )

    teamAllocationCache.mySurveyResponseSubmitted(queryClient, PHASE)

    expect(isInvalidated(teamAllocationKeys.survey.myResponse(PHASE))).toBe(true)
    expect(isInvalidated(teamAllocationKeys.survey.myResponse(OTHER_PHASE))).toBe(false)
    expect(isInvalidated(teamAllocationKeys.survey.form(PHASE))).toBe(false)
  })
})

describe('matchingConfigChanged', () => {
  it('invalidates the config, the attributes, the workspace and the survey form', () => {
    const keys = [
      teamAllocationKeys.matching.config(PHASE),
      teamAllocationKeys.matching.attributes(PHASE),
      teamAllocationKeys.matching.workspace(PHASE),
      teamAllocationKeys.survey.form(PHASE),
      teamAllocationKeys.config(PHASE),
    ]
    seed(...keys)

    teamAllocationCache.matchingConfigChanged(queryClient, PHASE)

    expectInvalidated(keys, true)
  })

  it('leaves the teams and the constraints alone', () => {
    const keys = [teamAllocationKeys.teams(PHASE), teamAllocationKeys.matching.constraints(PHASE)]
    seed(...keys)

    teamAllocationCache.matchingConfigChanged(queryClient, PHASE)

    expectInvalidated(keys, false)
  })
})

describe('constraintsChanged', () => {
  it('invalidates the constraints and the workspace only', () => {
    seed(
      teamAllocationKeys.matching.constraints(PHASE),
      teamAllocationKeys.matching.workspace(PHASE),
      teamAllocationKeys.teams(PHASE),
    )

    teamAllocationCache.constraintsChanged(queryClient, PHASE)

    expect(isInvalidated(teamAllocationKeys.matching.constraints(PHASE))).toBe(true)
    expect(isInvalidated(teamAllocationKeys.matching.workspace(PHASE))).toBe(true)
    expect(isInvalidated(teamAllocationKeys.teams(PHASE))).toBe(false)
  })
})

describe('matchingSaved', () => {
  it('invalidates the workspace, the publish preview, the saved waitlist and the allocations', () => {
    const keys = [
      teamAllocationKeys.matching.workspace(PHASE),
      teamAllocationKeys.matching.publishPreview(PHASE),
      teamAllocationKeys.matching.waitlist(PHASE),
      teamAllocationKeys.allocations(PHASE),
    ]
    seed(...keys, teamAllocationKeys.participants(PHASE))

    teamAllocationCache.matchingSaved(queryClient, PHASE)

    expectInvalidated(keys, true)
    expect(isInvalidated(teamAllocationKeys.participants(PHASE))).toBe(false)
  })
})

describe('matchingPublished', () => {
  it('invalidates the workspace, the placements students see and the pass status', () => {
    const keys = [
      teamAllocationKeys.matching.workspace(PHASE),
      teamAllocationKeys.matching.publishPreview(PHASE),
      teamAllocationKeys.matching.myPlacement(PHASE),
      teamAllocationKeys.participants(PHASE),
    ]
    seed(...keys)

    teamAllocationCache.matchingPublished(queryClient, PHASE)

    expectInvalidated(keys, true)
  })
})

describe('waitlistClosed', () => {
  it('invalidates the pass status of the participants', () => {
    seed(teamAllocationKeys.participants(PHASE), teamAllocationKeys.matching.workspace(PHASE))

    teamAllocationCache.waitlistClosed(queryClient, PHASE)

    expect(isInvalidated(teamAllocationKeys.participants(PHASE))).toBe(true)
    expect(isInvalidated(teamAllocationKeys.matching.workspace(PHASE))).toBe(false)
  })
})

describe('a key whose scoping id is missing', () => {
  it('is truncated at the missing segment rather than matching nothing', () => {
    seed(teamAllocationKeys.teams(PHASE), teamAllocationKeys.teams(OTHER_PHASE))

    teamAllocationCache.tutorsImported(queryClient, undefined)

    expect(isInvalidated(teamAllocationKeys.teams(PHASE))).toBe(true)
    expect(isInvalidated(teamAllocationKeys.teams(OTHER_PHASE))).toBe(true)
  })

  it('keeps the namespace, so other caches stay untouched', () => {
    seed(teamAllocationKeys.allocations(PHASE))

    teamAllocationCache.tutorsImported(queryClient, undefined)

    expect(isInvalidated(teamAllocationKeys.allocations(PHASE))).toBe(false)
  })
})
