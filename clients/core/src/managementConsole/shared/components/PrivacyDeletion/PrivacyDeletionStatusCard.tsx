import {
  DeletionRequestState,
  type PrivacyDeletionRequest,
} from '@core/network/queries/privacyStudentDataDeletion'
import { AlertTriangle, CircleCheck, CircleX, Loader2 } from 'lucide-react'

interface PrivacyDeletionStatusCardProps {
  request: PrivacyDeletionRequest
}

const requestStateLabel: Record<DeletionRequestState, string> = {
  [DeletionRequestState.pending_approval]: 'Waiting for admin approval',
  [DeletionRequestState.in_progress]: 'Deletion in progress',
  [DeletionRequestState.succeeded]: 'Deletion completed',
  [DeletionRequestState.failed]: 'Deletion failed',
  [DeletionRequestState.partially_failed]: 'Deletion partially completed',
  [DeletionRequestState.rejected]: 'Deletion request rejected',
}

function RequestStateIcon({ state }: { state: DeletionRequestState }) {
  const className = 'h-5 w-5'
  switch (state) {
    case DeletionRequestState.pending_approval:
    case DeletionRequestState.in_progress:
      return <Loader2 className={`${className} animate-spin`} />
    case DeletionRequestState.succeeded:
      return <CircleCheck className={className} />
    case DeletionRequestState.partially_failed:
      return <AlertTriangle className={className} />
    case DeletionRequestState.failed:
    case DeletionRequestState.rejected:
      return <CircleX className={className} />
  }
}

function toneForRequestState(state: DeletionRequestState): string {
  switch (state) {
    case DeletionRequestState.pending_approval:
    case DeletionRequestState.in_progress:
      return 'text-muted-foreground'
    case DeletionRequestState.succeeded:
      return 'text-green-600 dark:text-green-400'
    case DeletionRequestState.failed:
    case DeletionRequestState.rejected:
      return 'text-red-600 dark:text-red-400'
    case DeletionRequestState.partially_failed:
      return 'text-amber-600 dark:text-amber-400'
  }
}

export function PrivacyDeletionStatusCard({ request }: PrivacyDeletionStatusCardProps) {
  const tone = toneForRequestState(request.state)

  return (
    <div className='rounded-lg border border-border bg-muted p-4 flex flex-col gap-3'>
      <div className='flex items-start gap-3'>
        <div className={`lg:mx-2 ${tone}`}>
          <RequestStateIcon state={request.state} />
        </div>
        <div className='flex-1'>
          <p className='font-semibold text-foreground'>{requestStateLabel[request.state]}</p>
          <p className='text-xs text-muted-foreground mt-0.5'>
            Requested on {new Date(request.requested_at).toLocaleString()}
          </p>
          {request.auditor_responded_at && (
            <p className='text-xs text-muted-foreground mt-0.5'>
              Reviewed by {request.auditor_name || 'administrator'} on{' '}
              {new Date(request.auditor_responded_at).toLocaleString()}
            </p>
          )}
          {request.completed_at && (
            <p className='text-xs text-muted-foreground mt-0.5'>
              Completed on {new Date(request.completed_at).toLocaleString()}
            </p>
          )}
        </div>
      </div>

      {request.state === DeletionRequestState.rejected && request.auditor_note && (
        <div className='rounded border border-border bg-background px-3 py-2 text-sm text-foreground'>
          <p className='text-xs text-muted-foreground mb-1'>Reason</p>
          <p className='whitespace-pre-wrap'>{request.auditor_note}</p>
        </div>
      )}
    </div>
  )
}
