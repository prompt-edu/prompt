import type { MatchingStudent } from '../interfaces/matching'

export const SURVEY_STATUS_COLUMN_ID = 'surveyStatus'
export const SURVEY_SUBMITTED = 'Submitted'
export const SURVEY_NOT_SUBMITTED = 'Not submitted'
export const SURVEY_STATUS_OPTIONS = [SURVEY_SUBMITTED, SURVEY_NOT_SUBMITTED]

export const getSurveyStatus = (student: MatchingStudent | undefined): string =>
  student?.surveySubmitted ? SURVEY_SUBMITTED : SURVEY_NOT_SUBMITTED
