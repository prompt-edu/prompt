import type { CoursePhaseEnrollment } from '@core/managementConsole/shared/interfaces/StudentEnrollment'

// Phases come in course order, so everything before the current phase is what the student did so far.
export function getEarlierPhases(
  phases: CoursePhaseEnrollment[],
  currentCoursePhaseId: string,
): CoursePhaseEnrollment[] {
  const currentIndex = phases.findIndex((phase) => phase.coursePhaseId === currentCoursePhaseId)
  return currentIndex === -1 ? phases : phases.slice(0, currentIndex)
}
