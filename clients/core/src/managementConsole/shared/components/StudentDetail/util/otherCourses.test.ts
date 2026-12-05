import type { CourseEnrollment } from '@core/managementConsole/shared/interfaces/StudentEnrollment'
import { describe, expect, it } from 'vitest'
import { otherCourses } from './otherCourses'

const course = (courseId: string): CourseEnrollment => ({
  courseId,
  courseParticipationId: `${courseId}-participation`,
  studentReadableData: {},
  name: courseId,
  semesterTag: 'ws2526',
  courseType: 'practical course',
  ects: 10,
  startDate: null,
  endDate: null,
  longDescription: null,
  coursePhases: [],
})

describe('otherCourses', () => {
  it('leaves out the current course', () => {
    expect(
      otherCourses([course('a'), course('b'), course('c')], 'b').map((c) => c.courseId),
    ).toEqual(['a', 'c'])
    expect(otherCourses([course('a')], 'a')).toHaveLength(0)
  })
  it('keeps every course without a current course', () => {
    expect(otherCourses([course('a'), course('b')])).toHaveLength(2)
  })
})
