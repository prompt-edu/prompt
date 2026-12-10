import { describe, expect, it } from 'vitest'

import { teamAllocationKeys } from './keys'

const PHASE = 'phase-1'

describe('teamAllocationKeys', () => {
  it('builds the phase keys', () => {
    expect(teamAllocationKeys.teams(PHASE)).toEqual(['team_allocation_team', PHASE])
    expect(teamAllocationKeys.tutors(PHASE)).toEqual(['team_allocation_tutors', PHASE])
    expect(teamAllocationKeys.skills(PHASE)).toEqual(['team_allocation_skill', PHASE])
    expect(teamAllocationKeys.allocations(PHASE)).toEqual(['team_allocations', PHASE])
    expect(teamAllocationKeys.config(PHASE)).toEqual(['team_allocation_config', PHASE])
  })

  it('keeps a missing id in the key rather than coercing it', () => {
    expect(teamAllocationKeys.teams(undefined)).toEqual(['team_allocation_team', undefined])
  })

  it('builds the survey keys', () => {
    expect(teamAllocationKeys.survey.form(PHASE)).toEqual(['team_allocation_survey_form', PHASE])
    expect(teamAllocationKeys.survey.myResponse(PHASE)).toEqual([
      'team_allocation_student_survey_response',
      PHASE,
    ])
    expect(teamAllocationKeys.survey.timeframe(PHASE)).toEqual([
      'team_allocation_survey_timeframe',
      PHASE,
    ])
    expect(teamAllocationKeys.survey.statistics(PHASE)).toEqual([
      'team_allocation_survey_statistics',
      PHASE,
    ])
  })

  it('builds the matching keys', () => {
    expect(teamAllocationKeys.matching.config(PHASE)).toEqual([
      'team_allocation_matching_config',
      PHASE,
    ])
    expect(teamAllocationKeys.matching.attributes(PHASE)).toEqual([
      'team_allocation_matching_attributes',
      PHASE,
    ])
    expect(teamAllocationKeys.matching.constraints(PHASE)).toEqual([
      'team_allocation_matching_constraints',
      PHASE,
    ])
    expect(teamAllocationKeys.matching.workspace(PHASE)).toEqual([
      'team_allocation_matching_workspace',
      PHASE,
    ])
    expect(teamAllocationKeys.matching.run(PHASE)).toEqual(['team_allocation_matching_run', PHASE])
    expect(teamAllocationKeys.matching.publishPreview(PHASE)).toEqual([
      'team_allocation_matching_publish_preview',
      PHASE,
    ])
    expect(teamAllocationKeys.matching.myPlacement(PHASE)).toEqual([
      'team_allocation_matching_my_placement',
      PHASE,
    ])
    expect(teamAllocationKeys.matching.waitlist(PHASE)).toEqual([
      'team_allocation_matching_waitlist',
      PHASE,
    ])
  })

  it('builds the tutor import keys, including the one shared with Self Team Allocation', () => {
    expect(teamAllocationKeys.tutorImport.studentsOfPhase(PHASE)).toEqual(['students', PHASE])
    expect(teamAllocationKeys.tutorImport.studentSearch('ab')).toEqual(['student-search', 'ab'])
    expect(teamAllocationKeys.tutorImport.courseStaff('course-1')).toEqual([
      'team_allocation_course_staff',
      'course-1',
    ])
  })

  it('reproduces the key owned by the shared state package', () => {
    expect(teamAllocationKeys.participants(PHASE)).toEqual(['participants', PHASE])
  })
})
