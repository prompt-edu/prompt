import { StudentNotesAndHistory as StudentNotesAndHistoryPanel } from '@core/managementConsole/shared/components/StudentHistory/StudentNotesAndHistory'
import { TooltipProvider } from '@tumaet/prompt-ui-components'

export function StudentNotesAndHistory({
  studentId,
  currentCourseId,
}: {
  studentId: string
  currentCourseId?: string
}) {
  return (
    <TooltipProvider>
      <StudentNotesAndHistoryPanel studentId={studentId} currentCourseId={currentCourseId} />
    </TooltipProvider>
  )
}
