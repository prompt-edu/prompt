import { useStudentEnrollments } from '@core/network/hooks/useStudentEnrollments'
import { Loader2 } from 'lucide-react'
import type { CourseEnrollment } from '../../interfaces/StudentEnrollment'
import { CourseEnrollmentSummary } from './CourseEnrollmentSummary'
import { StudentCourseEnrollment } from './StudentCourseEnrollment'
import { otherCourses } from './util/otherCourses'

interface CourseEnrollmentsProps {
  studentId: string
  currentCourseId?: string
}

export function CourseEnrollments({ studentId, currentCourseId }: CourseEnrollmentsProps) {
  const enrollments = useStudentEnrollments(studentId)
  const courses = otherCourses(enrollments.data?.courses ?? [], currentCourseId)

  return (
    <div className='flex flex-col gap-5'>
      {enrollments.isLoading && <Loader2 className='h-4 w-4 animate-spin' />}
      {enrollments.isError && <p className='text-destructive'>Failed to load enrollments</p>}
      {enrollments.isSuccess && (
        <>
          {courses.map((ce: CourseEnrollment) => (
            <div className='flex gap-4 w-full' key={ce.courseId}>
              <StudentCourseEnrollment courseEnrollment={ce} studentId={studentId} />
            </div>
          ))}
          <CourseEnrollmentSummary enrollments={courses} />
        </>
      )}
    </div>
  )
}
