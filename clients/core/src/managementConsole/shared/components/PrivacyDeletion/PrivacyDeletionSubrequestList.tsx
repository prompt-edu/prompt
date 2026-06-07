import {
  DeletionSubrequestState,
  type PrivacyDeletionSubrequest,
} from '@core/network/queries/privacyStudentDataDeletion'
import { CircleCheck, CircleDashed, CircleX, Loader2 } from 'lucide-react'

interface PrivacyDeletionSubrequestListProps {
  subrequests: PrivacyDeletionSubrequest[]
}

const subrequestStateLabel: Record<DeletionSubrequestState, string> = {
  [DeletionSubrequestState.pending]: 'Pending',
  [DeletionSubrequestState.in_progress]: 'In progress',
  [DeletionSubrequestState.succeeded]: 'Succeeded',
  [DeletionSubrequestState.failed]: 'Failed',
}

function SubrequestStateIcon({ state }: { state: DeletionSubrequestState }) {
  const className = 'h-4 w-4'
  switch (state) {
    case DeletionSubrequestState.pending:
      return <CircleDashed className={className} />
    case DeletionSubrequestState.in_progress:
      return <Loader2 className={`${className} animate-spin`} />
    case DeletionSubrequestState.succeeded:
      return <CircleCheck className={className} />
    case DeletionSubrequestState.failed:
      return <CircleX className={className} />
  }
}

function toneForSubrequestState(state: DeletionSubrequestState): string {
  switch (state) {
    case DeletionSubrequestState.pending:
    case DeletionSubrequestState.in_progress:
      return 'text-muted-foreground'
    case DeletionSubrequestState.succeeded:
      return 'text-green-600 dark:text-green-400'
    case DeletionSubrequestState.failed:
      return 'text-red-600 dark:text-red-400'
  }
}

export function PrivacyDeletionSubrequestList({ subrequests }: PrivacyDeletionSubrequestListProps) {
  if (subrequests.length === 0) return null

  return (
    <div className='rounded-lg border border-border'>
      <div className='px-4 py-2 border-b border-border'>
        <p className='text-sm font-medium'>Sources</p>
      </div>
      <ul className='divide-y divide-border'>
        {subrequests.map((sub) => (
          <li key={sub.id} className='px-4 py-3 flex items-start gap-3'>
            <div className={toneForSubrequestState(sub.state)}>
              <SubrequestStateIcon state={sub.state} />
            </div>
            <div className='flex-1 min-w-0'>
              <p className='text-sm font-medium'>{sub.source_name}</p>
              <p className='text-xs text-muted-foreground'>{subrequestStateLabel[sub.state]}</p>
              {sub.error_message && (
                <p className='text-xs text-red-600 dark:text-red-400 mt-1 whitespace-pre-wrap'>
                  {sub.error_message}
                </p>
              )}
            </div>
          </li>
        ))}
      </ul>
    </div>
  )
}
