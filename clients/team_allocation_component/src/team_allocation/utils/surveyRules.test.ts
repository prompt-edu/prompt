import type { Team } from '@tumaet/prompt-shared-state'
import { describe, expect, it } from 'vitest'
import { SkillLevel } from '../interfaces/skillResponse'
import type { SurveyForm } from '../interfaces/surveyForm'
import {
  buildSurveyResponse,
  hasSubmittedSurvey,
  hasSurveyQuestions,
  initialRanking,
  isSurveyComplete,
  rankedTeamCount,
  savedRankingFits,
} from './surveyRules'

const teams = (...ids: string[]): Team[] =>
  ids.map((id) => ({ id, name: id, members: [], tutors: [] }))

const form = (overrides: Partial<SurveyForm> = {}): SurveyForm => ({
  teams: teams('a', 'b', 'c', 'd'),
  skills: [{ id: 'swift', name: 'Swift' }],
  deadline: new Date('2026-12-31'),
  preferenceMode: 'all',
  topK: 2,
  skillsEnabled: true,
  ...overrides,
})

describe('rankedTeamCount', () => {
  it('ranks every team, the top k capped by the team count, or none', () => {
    expect(rankedTeamCount('all', 2, 4)).toBe(4)
    expect(rankedTeamCount('top_k', 2, 4)).toBe(2)
    expect(rankedTeamCount('top_k', 5, 4)).toBe(4)
    expect(rankedTeamCount('none', 2, 4)).toBe(0)
  })
})

describe('hasSurveyQuestions', () => {
  it('is false only when nothing is ranked and no skill is asked', () => {
    expect(hasSurveyQuestions(form())).toBe(true)
    expect(hasSurveyQuestions(form({ preferenceMode: 'none' }))).toBe(true)
    expect(hasSurveyQuestions(form({ preferenceMode: 'none', skillsEnabled: false }))).toBe(false)
    expect(hasSurveyQuestions(form({ preferenceMode: 'none', skills: [] }))).toBe(false)
  })
})

describe('initialRanking', () => {
  const shuffled = ['d', 'b', 'a', 'c']

  it('starts from the saved ranking and appends the rest in the shuffled order', () => {
    const response = {
      teamPreferences: [
        { teamID: 'c', preference: 2 },
        { teamID: 'a', preference: 1 },
      ],
      skillResponses: [],
    }
    expect(initialRanking(form({ preferenceMode: 'top_k' }), response, shuffled)).toEqual([
      'a',
      'c',
      'd',
      'b',
    ])
  })

  it('drops a saved ranking that no longer fits the mode or the teams', () => {
    const response = {
      teamPreferences: [
        { teamID: 'c', preference: 2 },
        { teamID: 'gone', preference: 1 },
      ],
      skillResponses: [],
    }
    expect(initialRanking(form({ preferenceMode: 'top_k' }), response, shuffled)).toEqual(shuffled)
    expect(initialRanking(form(), response, shuffled)).toEqual(shuffled)
    expect(initialRanking(form(), undefined, shuffled)).toEqual(shuffled)
  })
})

describe('buildSurveyResponse and isSurveyComplete', () => {
  const ratings = { swift: SkillLevel.GOOD }

  it('sends every team for all', () => {
    expect(buildSurveyResponse(form(), ['b', 'a', 'c', 'd'], ratings).teamPreferences).toEqual([
      { teamID: 'b', preference: 1 },
      { teamID: 'a', preference: 2 },
      { teamID: 'c', preference: 3 },
      { teamID: 'd', preference: 4 },
    ])
  })

  it('sends exactly k teams for top k and none for no ranking', () => {
    const ranking = ['b', 'a', 'c', 'd']
    expect(
      buildSurveyResponse(form({ preferenceMode: 'top_k' }), ranking, ratings).teamPreferences,
    ).toEqual([
      { teamID: 'b', preference: 1 },
      { teamID: 'a', preference: 2 },
    ])
    expect(
      buildSurveyResponse(form({ preferenceMode: 'none' }), ranking, ratings).teamPreferences,
    ).toEqual([])
  })

  it('sends skills only when the form asks for them', () => {
    expect(buildSurveyResponse(form(), [], ratings).skillResponses).toEqual([
      { skillID: 'swift', skillLevel: SkillLevel.GOOD },
    ])
    expect(buildSurveyResponse(form({ skillsEnabled: false }), [], ratings).skillResponses).toEqual(
      [],
    )
  })

  it('needs every asked skill rated', () => {
    expect(isSurveyComplete(form(), ['a', 'b', 'c', 'd'], ratings, true)).toBe(true)
    expect(isSurveyComplete(form(), ['a', 'b', 'c', 'd'], {}, true)).toBe(false)
    expect(isSurveyComplete(form({ skillsEnabled: false }), ['a', 'b', 'c', 'd'], {}, true)).toBe(
      true,
    )
  })

  it('does not take the untouched random order as a ranking', () => {
    const ranking = ['a', 'b', 'c', 'd']
    expect(isSurveyComplete(form(), ranking, ratings, false)).toBe(false)
    expect(isSurveyComplete(form({ preferenceMode: 'top_k' }), ranking, ratings, false)).toBe(false)
    expect(isSurveyComplete(form({ preferenceMode: 'none' }), [], ratings, false)).toBe(true)
  })
})

describe('savedRankingFits', () => {
  const ranked = (...ids: string[]) => ({
    teamPreferences: ids.map((teamID, i) => ({ teamID, preference: i + 1 })),
    skillResponses: [],
  })

  it('fails once k or the teams changed after submitting', () => {
    const topTwo = form({ preferenceMode: 'top_k', topK: 2 })
    expect(savedRankingFits(topTwo, ranked('a', 'b'))).toBe(true)
    expect(savedRankingFits(form({ preferenceMode: 'top_k', topK: 3 }), ranked('a', 'b'))).toBe(
      false,
    )
    expect(
      savedRankingFits(form({ teams: teams('a', 'c', 'd') }), ranked('a', 'b', 'c', 'd')),
    ).toBe(false)
    expect(savedRankingFits(topTwo, undefined)).toBe(false)
    expect(savedRankingFits(form({ preferenceMode: 'none' }), undefined)).toBe(true)
  })
})

describe('hasSubmittedSurvey', () => {
  const prefs = ['a', 'b', 'c', 'd'].map((teamID, i) => ({ teamID, preference: i + 1 }))
  const skills = [{ skillID: 'swift', skillLevel: SkillLevel.OK }]

  it('needs the parts the form asks for', () => {
    expect(hasSubmittedSurvey(form(), { teamPreferences: prefs, skillResponses: skills })).toBe(
      true,
    )
    expect(hasSubmittedSurvey(form(), { teamPreferences: prefs, skillResponses: [] })).toBe(false)
    expect(
      hasSubmittedSurvey(form({ skillsEnabled: false }), {
        teamPreferences: prefs,
        skillResponses: [],
      }),
    ).toBe(true)
    expect(
      hasSubmittedSurvey(form({ preferenceMode: 'none' }), {
        teamPreferences: [],
        skillResponses: skills,
      }),
    ).toBe(true)
    expect(hasSubmittedSurvey(form(), undefined)).toBe(false)
  })

  it('is false when the saved ranking no longer fits or a new skill was added', () => {
    expect(
      hasSubmittedSurvey(form({ preferenceMode: 'top_k', topK: 2 }), {
        teamPreferences: prefs,
        skillResponses: skills,
      }),
    ).toBe(false)
    expect(
      hasSubmittedSurvey(
        form({
          skills: [
            { id: 'swift', name: 'Swift' },
            { id: 'go', name: 'Go' },
          ],
        }),
        { teamPreferences: prefs, skillResponses: skills },
      ),
    ).toBe(false)
  })
})
