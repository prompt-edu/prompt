import type { ConstraintInput, MatchingConfigInput } from '../interfaces/matching'

type DataSettings = Pick<MatchingConfigInput, 'surveyEnabled' | 'skillsEnabled' | 'levelSource'>

// Only a minimum needs students with the value; a maximum is met by nobody having it
const needsStudents = (constraint: ConstraintInput) =>
  constraint.active && (constraint.min ?? 0) > 0

/** Counts the active constraints that ask for data these settings do not collect, so no run can meet them. */
export const unusableConstraintCounts = (constraints: ConstraintInput[], config: DataSettings) => ({
  skills:
    config.surveyEnabled && config.skillsEnabled
      ? 0
      : constraints.filter((c) => needsStudents(c) && c.attributeKey.startsWith('skill:')).length,
  level:
    config.levelSource !== 'none'
      ? 0
      : constraints.filter((c) => needsStudents(c) && c.attributeKey === 'level').length,
})
