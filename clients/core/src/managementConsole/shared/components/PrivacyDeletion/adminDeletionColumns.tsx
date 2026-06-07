import {
  type AdminPrivacyDeletionRequest,
  DeletionRequestState,
  DeletionSubrequestState,
  type PrivacyDeletionSubrequest,
} from '@core/network/queries/privacyStudentDataDeletion'
import { ColumnDef } from '@tanstack/react-table'
import { HoverInfoText } from '../Privacy/HoverInfoText'
import { RequesterDisplay } from '../Privacy/RequesterDisplay'

export const deletionRequestStateLabel: Record<DeletionRequestState, string> = {
  [DeletionRequestState.pending_approval]: 'Pending approval',
  [DeletionRequestState.in_progress]: 'In progress',
  [DeletionRequestState.succeeded]: 'Completed',
  [DeletionRequestState.failed]: 'Failed',
  [DeletionRequestState.partially_failed]: 'Partially failed',
  [DeletionRequestState.rejected]: 'Rejected',
}

function CountWithTooltip({ subs, label }: { subs: PrivacyDeletionSubrequest[]; label: string }) {
  if (subs.length === 0) return <span className='text-muted-foreground'>0 {label}</span>
  return (
    <HoverInfoText
      content={
        <ul className='text-xs space-y-0.5'>
          {subs.map((s) => (
            <li key={s.id}>{s.source_name}</li>
          ))}
        </ul>
      }
    >
      {subs.length} {label}
    </HoverInfoText>
  )
}

function SourceSummaryCell({ subs }: { subs: PrivacyDeletionSubrequest[] }) {
  if (subs.length === 0) return <span className='text-muted-foreground'>—</span>

  const succeeded = subs.filter((s) => s.state === DeletionSubrequestState.succeeded)
  const inProgress = subs.filter((s) => s.state === DeletionSubrequestState.in_progress)
  const pending = subs.filter((s) => s.state === DeletionSubrequestState.pending)
  const failed = subs.filter((s) => s.state === DeletionSubrequestState.failed)

  return (
    <div className='flex flex-col gap-0.5 text-sm'>
      <span className='text-muted-foreground text-xs'>{subs.length} total</span>
      <div className='flex flex-wrap gap-x-3 gap-y-0.5'>
        <CountWithTooltip subs={succeeded} label='ok' />
        {inProgress.length > 0 && <CountWithTooltip subs={inProgress} label='in progress' />}
        {pending.length > 0 && <CountWithTooltip subs={pending} label='pending' />}
        {failed.length > 0 && <CountWithTooltip subs={failed} label='failed' />}
      </div>
    </div>
  )
}

export const adminDeletionColumns: ColumnDef<AdminPrivacyDeletionRequest>[] = [
  {
    accessorKey: 'state',
    header: 'State',
    cell: ({ row }) => deletionRequestStateLabel[row.original.state],
  },
  {
    id: 'requester',
    header: 'Requester',
    cell: ({ row }) => <RequesterDisplay {...row.original} />,
  },
  {
    accessorKey: 'requested_at',
    header: 'Requested',
    cell: (info) => new Date(info.getValue<string>()).toLocaleString(),
  },
  {
    id: 'reviewed',
    header: 'Reviewed',
    cell: ({ row }) => {
      const { auditor_name, auditor_email, auditor_responded_at } = row.original
      if (!auditor_responded_at) return <span className='text-muted-foreground text-sm'>—</span>
      const name = auditor_name || auditor_email || 'administrator'
      return (
        <div className='flex flex-col text-sm'>
          <span>{name}</span>
          <span className='text-muted-foreground text-xs'>
            on {new Date(auditor_responded_at).toLocaleString()}
          </span>
        </div>
      )
    },
  },
  {
    accessorKey: 'completed_at',
    header: 'Completed',
    cell: ({ row }) => {
      const completedAt = row.original.completed_at
      if (!completedAt) return <span className='text-muted-foreground text-sm'>—</span>
      return <span className='text-sm'>{new Date(completedAt).toLocaleString()}</span>
    },
  },
  {
    id: 'sources',
    header: 'Sources',
    cell: ({ row }) => <SourceSummaryCell subs={row.original.subrequests} />,
  },
]
