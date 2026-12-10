type Id = string | undefined

export const teamAllocationKeys = {
  teams: (phaseId: Id) => ['team_allocation_team', phaseId] as const,
  tutors: (phaseId: Id) => ['team_allocation_tutors', phaseId] as const,
  skills: (phaseId: Id) => ['team_allocation_skill', phaseId] as const,
  allocations: (phaseId: Id) => ['team_allocations', phaseId] as const,
  config: (phaseId: Id) => ['team_allocation_config', phaseId] as const,
  survey: {
    form: (phaseId: Id) => ['team_allocation_survey_form', phaseId] as const,
    myResponse: (phaseId: Id) => ['team_allocation_student_survey_response', phaseId] as const,
    timeframe: (phaseId: Id) => ['team_allocation_survey_timeframe', phaseId] as const,
    statistics: (phaseId: Id) => ['team_allocation_survey_statistics', phaseId] as const,
  },
  matching: {
    config: (phaseId: Id) => ['team_allocation_matching_config', phaseId] as const,
    attributes: (phaseId: Id) => ['team_allocation_matching_attributes', phaseId] as const,
    constraints: (phaseId: Id) => ['team_allocation_matching_constraints', phaseId] as const,
    valueLists: (phaseId: Id) => ['team_allocation_matching_value_lists', phaseId] as const,
    workspace: (phaseId: Id) => ['team_allocation_matching_workspace', phaseId] as const,
    run: (phaseId: Id) => ['team_allocation_matching_run', phaseId] as const,
    publishPreview: (phaseId: Id) => ['team_allocation_matching_publish_preview', phaseId] as const,
    // Names the ops mutation, so a refetch can wait until no change is in flight
    ops: (phaseId: Id) => ['team_allocation_matching_ops', phaseId] as const,
    myPlacement: (phaseId: Id) => ['team_allocation_matching_my_placement', phaseId] as const,
    waitlist: (phaseId: Id) => ['team_allocation_matching_waitlist', phaseId] as const,
  },
  tutorImport: {
    // Self Team Allocation reads the same endpoint under the same literal, so the entry is shared
    studentsOfPhase: (phaseId: Id) => ['students', phaseId] as const,
    studentSearch: (searchString: string) => ['student-search', searchString] as const,
    courseStaff: (courseId: Id) => ['team_allocation_course_staff', courseId] as const,
  },
  // Owned by @tumaet/prompt-shared-state: react-query is a Module Federation singleton, so this
  // entry is shared with core and must keep its literal
  participants: (phaseId: Id) => ['participants', phaseId] as const,
}
