import { StudentCoursePhaseEnrollment } from '@core/managementConsole/shared/components/StudentDetail/StudentCoursePhaseEnrollment'
import { useStudentEnrollments } from '@core/network/hooks/useStudentEnrollments'
import { Card, TooltipProvider } from '@tumaet/prompt-ui-components'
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
  if (!courseEnrollment || phases.length === 0) return null

  return (
    <TooltipProvider>
      <Card className='flex flex-col gap-2.5 p-3'>
        <h3 className='text-sm font-semibold'>Earlier phases</h3>
        <p className='-mt-1.5 text-xs text-muted-foreground'>
          What the student did in this course before this phase
        </p>
        {/* Every phase brings its own bottom margin, the card padding is enough after the last one */}
        <div className='-mb-[0.85rem] w-full'>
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
      </Card>
    </TooltipProvider>
  )
}
