import { useQuery } from '@tanstack/react-query'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  QueryGate,
} from '@tumaet/prompt-ui-components'
import { ClipboardCheck, Loader2, Users } from 'lucide-react'
import { useMemo } from 'react'
import { useParams } from 'react-router-dom'
import { teamAllocationKeys } from '../../../../network/cache'
import { getMatchingWorkspace } from '../../../../network/queries/getMatchingWorkspace'
import { runStudentDataChecks } from '../../../../utils/studentDataChecks'
import { CheckItem } from './CheckItem'
import { DataCompletionSummary } from './DataCompletionSummary'

export const PreviousPhaseDataCheck = () => {
  const { phaseId } = useParams<{ phaseId: string }>()

  const workspaceQuery = useQuery({
    queryKey: teamAllocationKeys.matching.workspace(phaseId),
    queryFn: () => getMatchingWorkspace(phaseId ?? ''),
  })

  const workspace = workspaceQuery.data

  // The levels in the workspace come from the saved level source
  const checks = useMemo(
    () =>
      workspace && workspace.students.length > 0
        ? runStudentDataChecks(workspace.students, workspace.config.levelSource)
        : [],
    [workspace],
  )

  return (
    <Card>
      <CardHeader>
        <CardTitle className='flex items-center gap-2'>
          <ClipboardCheck className='h-5 w-5' />
          Previous Phase Data
        </CardTitle>
        <CardDescription>
          The matching uses data from earlier phases for constraints and the level. These checks
          show if this data is present for all students.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <QueryGate
          queries={[workspaceQuery]}
          loadingFallback={
            <div className='flex justify-center p-6'>
              <Loader2 className='h-8 w-8 animate-spin text-primary' />
            </div>
          }
        >
          {checks.length === 0 ? (
            <div className='p-6 text-center'>
              <Users className='h-12 w-12 text-muted-foreground mx-auto mb-4' />
              <h3 className='text-lg font-medium mb-2'>No student data available</h3>
              <p className='text-muted-foreground'>
                There are no students enrolled in this phase yet.
              </p>
            </div>
          ) : (
            <div className='space-y-4'>
              <DataCompletionSummary checks={checks} />
              {checks.map((check) => (
                <CheckItem key={check.label} check={check} />
              ))}
            </div>
          )}
        </QueryGate>
      </CardContent>
    </Card>
  )
}
