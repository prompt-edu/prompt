import { InstructorNotes } from '@core/managementConsole/shared/components/InstructorNote/InstructorNotes'
import { ShowForRole } from '@core/managementConsole/shared/components/ShowForRole'
import { CourseEnrollments } from '@core/managementConsole/shared/components/StudentDetail/CourseEnrollmentList'
import { otherCourses } from '@core/managementConsole/shared/components/StudentDetail/util/otherCourses'
import { useStudentEnrollments } from '@core/network/hooks/useStudentEnrollments'
import { Role } from '@tumaet/prompt-shared-state'
import { Card } from '@tumaet/prompt-ui-components'

interface StudentNotesAndHistoryProps {
  studentId: string
  // Leaves this course out of the history, and the history out when no other course remains
  currentCourseId?: string
}

export function StudentNotesAndHistory({
  studentId,
  currentCourseId,
}: StudentNotesAndHistoryProps) {
  // Same query as CourseEnrollments, so this shares its request
  const enrollments = useStudentEnrollments(studentId)
  const showHistory =
    !currentCourseId ||
    enrollments.isError ||
    otherCourses(enrollments.data?.courses ?? [], currentCourseId).length > 0

  return (
    <>
      <ShowForRole roles={[Role.PROMPT_ADMIN, Role.PROMPT_LECTURER]}>
        <Card className='p-3'>
          <InstructorNotes studentId={studentId} />
        </Card>
      </ShowForRole>
      {showHistory && (
        <Card className='p-3'>
          <CourseEnrollments studentId={studentId} currentCourseId={currentCourseId} />
        </Card>
      )}
    </>
  )
}
