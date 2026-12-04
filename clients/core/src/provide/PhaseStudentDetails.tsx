import { StudentCoursePhaseEnrollment } from '@core/managementConsole/shared/components/StudentDetail/StudentCoursePhaseEnrollment'
import { useStudentEnrollments } from '@core/network/hooks/useStudentEnrollments'
import { TooltipProvider } from '@tumaet/prompt-ui-components'
import { Loader2 } from 'lucide-react'
import { getEarlierPhases } from './phaseStudentDetailsUtils'

interface PhaseStudentDetailsProps {
  courseId: string
  coursePhaseId: string
  courseParticipationId: string
  studentId: string
}

export function PhaseStudentDetails({
  courseId,
  coursePhaseId,
  courseParticipationId,
  studentId,
}: PhaseStudentDetailsProps) {
  const enrollments = useStudentEnrollments(studentId)
  const courseEnrollment = enrollments.data?.courses.find(
    (ce) => ce.courseParticipationId === courseParticipationId && ce.courseId === courseId,
  )
  const phases = getEarlierPhases(courseEnrollment?.coursePhases ?? [], coursePhaseId)

  if (enrollments.isLoading) return <Loader2 className='h-4 w-4 animate-spin' />
  if (!courseEnrollment) return null

  return (
    <TooltipProvider>
      <div className='w-full'>
        {phases.map((phase, index) => (
          <StudentCoursePhaseEnrollment
            key={phase.coursePhaseId}
            coursePhaseEnrollment={phase}
            courseEnrollment={courseEnrollment}
            studentId={studentId}
            courseId={courseId}
            current={false}
            showLine={index === phases.length - 1}
          />
        ))}
      </div>
    </TooltipProvider>
  )
}
