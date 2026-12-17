import type { ApplicationQuestionText } from '@core/interfaces/application/applicationQuestion/applicationQuestionText'
import { ApplicationStatus } from '@core/interfaces/application/applicationStatus'
import { PassStatus } from '@tumaet/prompt-shared-state'
import { describe, expect, it } from 'vitest'
import type { ApplicationParticipation } from '../../../interfaces/applicationParticipation'
import { buildApplicationCsvContent } from './downloadApplications'

const participation: ApplicationParticipation = {
  coursePhaseID: 'phase-1',
  courseParticipationID: 'participation-1',
  passStatus: PassStatus.PASSED,
  restrictedData: {},
  student: {
    firstName: 'Ada',
    lastName: 'Lovelace',
    email: 'ada@example.com',
    matriculationNumber: '01234567',
    universityLogin: 'ab12cde',
    hasUniversityAccount: true,
  },
  score: 5,
}

const question: ApplicationQuestionText = {
  id: 'question-1',
  coursePhaseID: 'phase-1',
  title: 'Motivation',
  isRequired: true,
  orderNum: 1,
}

const BASE_HEADER =
  '"firstName";"lastName";"email";"matriculationNumber";"universityLogin";"hasUniversityAccount";"gender";"passStatus";"score"'
const BASE_ROW = `"Ada";"Lovelace";"ada@example.com";"01234567";"ab12cde";true;"";"${PassStatus.PASSED}";5`

// Exports one applicant whose only answer is the given text
const exportAnswer = (answer: string, title = question.title): string =>
  buildApplicationCsvContent(
    [participation],
    [],
    { questionsText: [{ ...question, title }], questionsMultiSelect: [], questionsFileUpload: [] },
    {
      [participation.courseParticipationID]: {
        id: 'application-1',
        status: ApplicationStatus.STATUS_APPLIED,
        answersText: [
          {
            id: 'answer-1',
            applicationQuestionID: question.id,
            courseParticipationID: participation.courseParticipationID,
            answer,
          },
        ],
        answersMultiSelect: [],
        answersFileUpload: [],
      },
    },
  )

describe('buildApplicationCsvContent', () => {
  it('quotes text and leaves numbers and booleans bare', () => {
    expect(exportAnswer('I like teamwork')).toBe(
      `${BASE_HEADER};"Motivation"\n${BASE_ROW};"I like teamwork"`,
    )
  })

  it('keeps an answer with a quote and a separator in one cell', () => {
    expect(exportAnswer('I said "hello"; then left')).toBe(
      `${BASE_HEADER};"Motivation"\n${BASE_ROW};"I said ""hello""; then left"`,
    )
  })

  it('writes an answer that starts with = as text, not as a formula', () => {
    expect(exportAnswer('=HYPERLINK("http://evil.test";"Click")')).toBe(
      `${BASE_HEADER};"Motivation"\n${BASE_ROW};"'=HYPERLINK(""http://evil.test"";""Click"")"`,
    )
  })

  it('keeps a multi-line answer in one cell', () => {
    expect(exportAnswer('First line\nSecond line')).toBe(
      `${BASE_HEADER};"Motivation"\n${BASE_ROW};"First line\nSecond line"`,
    )
  })

  it('quotes a question title the same way as an answer', () => {
    expect(exportAnswer('yes', 'Why "PROMPT"; why now?')).toBe(
      `${BASE_HEADER};"Why ""PROMPT""; why now?"\n${BASE_ROW};"yes"`,
    )
  })
})
