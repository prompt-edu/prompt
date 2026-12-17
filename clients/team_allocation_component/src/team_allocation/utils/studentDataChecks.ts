import type { ConstraintInput, LevelSource, MatchingStudent } from '../interfaces/matching'
import type { ValidationResult } from '../interfaces/validationResult'
import { getChecks } from './checksConfig'

export const runStudentDataChecks = (
  students: MatchingStudent[],
  levelSource: LevelSource,
  constraints: Pick<ConstraintInput, 'attributeKey' | 'active'>[] = [],
): ValidationResult[] =>
  getChecks(levelSource, constraints).map(
    ({ label, isPresent, missingMessage, problemDescription, details, icon }) => {
      const validStudents = students.filter(isPresent)
      const completionRate =
        students.length > 0 ? Math.round((validStudents.length / students.length) * 100) : 0
      const allValid = validStudents.length === students.length && students.length > 0
      const noneValid = validStudents.length === 0

      return {
        label,
        isValid: allValid,
        completionRate,
        icon,
        details: allValid || noneValid ? details : undefined,
        problemDescription: allValid
          ? undefined
          : noneValid
            ? problemDescription
            : `${validStudents.length} of ${students.length} students have ${missingMessage}.`,
      }
    },
  )
