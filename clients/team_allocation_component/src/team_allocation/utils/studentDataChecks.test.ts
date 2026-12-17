import { describe, expect, it } from 'vitest'
import type { MatchingStudent } from '../interfaces/matching'
import { runStudentDataChecks } from './studentDataChecks'
import { getSurveyStatus, SURVEY_NOT_SUBMITTED, SURVEY_SUBMITTED } from './surveyStatus'

const completeStudent = (overrides: Partial<MatchingStudent> = {}): MatchingStudent => ({
  courseParticipationId: 'participation-1',
  studentId: 'student-1',
  firstName: 'Ada',
  lastName: 'Lovelace',
  email: 'ada@example.com',
  gender: 'female',
  nationality: 'GB',
  studyProgram: 'Informatics',
  studyDegree: 'master',
  semester: 3,
  level: 4,
  surveySubmitted: true,
  preferences: [{ teamId: 'team-1', rank: 1 }],
  attributes: { device: ['MacBook'], level: ['4'] },
  ...overrides,
})

describe('survey status', () => {
  it('follows the submission flag of the workspace', () => {
    expect(getSurveyStatus(completeStudent())).toBe(SURVEY_SUBMITTED)
    expect(getSurveyStatus(completeStudent({ surveySubmitted: false }))).toBe(SURVEY_NOT_SUBMITTED)
    expect(getSurveyStatus(undefined)).toBe(SURVEY_NOT_SUBMITTED)
  })
})

describe('runStudentDataChecks', () => {
  it('marks every check valid when all students have all data', () => {
    const checks = runStudentDataChecks(
      [completeStudent(), completeStudent({ courseParticipationId: 'participation-2' })],
      'assessment',
    )
    expect(checks.map((check) => check.label)).toEqual(['Devices', 'Level'])
    expect(checks.every((check) => check.isValid)).toBe(true)
  })

  it('reports how many students have the data when only some do', () => {
    const checks = runStudentDataChecks(
      [completeStudent(), completeStudent({ attributes: { device: [] } })],
      'assessment',
    )
    const devices = checks.find((check) => check.label === 'Devices')
    expect(devices?.isValid).toBe(false)
    expect(devices?.completionRate).toBe(50)
    expect(devices?.problemDescription).toBe('1 of 2 students have devices information.')
  })

  it('counts the unknown level as missing and explains where the level comes from', () => {
    const level = runStudentDataChecks([completeStudent({ level: 0 })], 'application').find(
      (check) => check.label === 'Level',
    )
    expect(level?.isValid).toBe(false)
    expect(level?.problemDescription).toBe('All students are missing a level.')
    expect(level?.details).toContain('application score')
  })

  it('does not check the level when the phase has no level source', () => {
    const labels = runStudentDataChecks([completeStudent({ level: 0 })], 'none').map(
      (check) => check.label,
    )
    expect(labels).toEqual(['Devices'])
  })

  it('does not round a nearly complete check up to valid', () => {
    const students = Array.from({ length: 300 }, () => completeStudent())
    students[0] = completeStudent({ attributes: {} })
    const devices = runStudentDataChecks(students, 'none').find(
      (check) => check.label === 'Devices',
    )
    expect(devices?.completionRate).toBe(100)
    expect(devices?.isValid).toBe(false)
  })

  it('checks nationality and study program only while an active constraint uses them', () => {
    const students = [
      completeStudent(),
      completeStudent({ nationality: null, studyProgram: 'Other' }),
    ]
    expect(runStudentDataChecks(students, 'none').map((check) => check.label)).toEqual(['Devices'])

    const constraints = [
      { attributeKey: 'nationality', active: true },
      { attributeKey: 'studyProgram', active: true },
      { attributeKey: 'gender', active: false },
    ]
    const checks = runStudentDataChecks(students, 'none', constraints)
    expect(checks.map((check) => check.label)).toEqual(['Devices', 'Nationality', 'Study program'])
    expect(checks[1].problemDescription).toBe('1 of 2 students have a nationality.')
    expect(checks[2].problemDescription).toBe(
      '1 of 2 students have a study program from the central list.',
    )

    const noneOnTheList = runStudentDataChecks(
      [completeStudent({ studyProgram: 'Other' })],
      'none',
      constraints,
    )[2]
    expect(noneOnTheList.problemDescription).toBe(
      'No student has a study program from the central list.',
    )
    expect(noneOnTheList.details).toContain('Admin > Study Programs')

    const inactive = constraints.map((c) => ({ ...c, active: false }))
    expect(runStudentDataChecks(students, 'none', inactive)).toHaveLength(1)
  })
})
