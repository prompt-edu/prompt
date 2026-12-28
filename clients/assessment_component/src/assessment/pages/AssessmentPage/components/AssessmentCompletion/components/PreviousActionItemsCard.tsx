import { useCourseStore } from '@tumaet/prompt-shared-state'
import { Button, Card, CardContent, CardHeader, CardTitle } from '@tumaet/prompt-ui-components'
import { format } from 'date-fns'
import { AlertCircle, Loader2 } from 'lucide-react'
import { useParams } from 'react-router-dom'

import { useGetPreviousAssessment } from '../../../../hooks/useGetPreviousAssessment'
import { getPreviousActionItemsState } from '../utils/getPreviousActionItemsState'

export function PreviousActionItemsCard() {
  const { courseId } = useParams<{ courseId: string }>()
  const { courses } = useCourseStore()
  const previousAssessmentQuery = useGetPreviousAssessment()
  const state = getPreviousActionItemsState(previousAssessmentQuery)

  const phaseName =
    state.kind === 'present'
      ? courses
          .find((course) => course.id === courseId)
          ?.coursePhases.find((phase) => phase.id === state.previousAssessment.coursePhaseID)?.name
      : undefined

  return (
    <Card>
      <CardHeader>
        <CardTitle>Previous Action Items</CardTitle>
        <p className='text-xs text-gray-500 dark:text-gray-400 mt-1'>
          {state.kind === 'present'
            ? `From ${phaseName ?? 'an earlier assessment'}, finalized on ${format(
                new Date(state.previousAssessment.completedAt),
                'MMM d, yyyy',
              )}. Read-only.`
            : "Action items from this student's previous assessment in this course."}
        </p>
      </CardHeader>
      <CardContent className='space-y-2'>
        {state.kind === 'loading' && (
          <Loader2 className='h-5 w-5 animate-spin text-muted-foreground' />
        )}

        {state.kind === 'failed' && (
          <div className='flex items-center gap-2 text-destructive text-xs p-2 bg-destructive/10 rounded-md'>
            <AlertCircle className='h-3 w-3' />
            <p className='grow'>Could not load the previous action items.</p>
            <Button
              variant='outline'
              size='sm'
              onClick={() => previousAssessmentQuery.refetch()}
              disabled={previousAssessmentQuery.isFetching}
            >
              Retry
            </Button>
          </div>
        )}

        {state.kind === 'none' && (
          <div className='text-sm text-muted-foreground'>
            No previous assessment for this student.
          </div>
        )}

        {state.kind === 'present' && state.previousAssessment.actionItems.length === 0 && (
          <div className='text-sm text-muted-foreground'>
            The previous assessment has no action items.
          </div>
        )}

        {state.kind === 'present' && state.previousAssessment.actionItems.length > 0 && (
          <ul className='space-y-2'>
            {state.previousAssessment.actionItems.map((item) => (
              <li
                key={item.id}
                className='rounded-md border bg-muted/50 px-3 py-2 text-sm whitespace-pre-wrap'
              >
                {item.action}
              </li>
            ))}
          </ul>
        )}
      </CardContent>
    </Card>
  )
}
