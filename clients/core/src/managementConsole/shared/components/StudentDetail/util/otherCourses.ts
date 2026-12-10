import type { CourseEnrollment } from '@core/managementConsole/shared/interfaces/StudentEnrollment'

// Without a current course every course counts as another one.
export function otherCourses(
  courses: CourseEnrollment[],
  currentCourseId?: string,
): CourseEnrollment[] {
  return courses.filter((course) => course.courseId !== currentCourseId)
}
