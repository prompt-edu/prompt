import {
  type AdminPrivacyExport,
  deleteExport,
  ExportStatus,
  getAllExports,
} from '@core/network/queries/privacyStudentDataExport'
import {
  type AdminPrivacyDeletionRequest,
  DeletionRequestState,
  getAllDeletionRequests,
} from '@core/network/queries/privacyStudentDataDeletion'
import {
  ManagementPageHeader,
  PromptTable,
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from '@tumaet/prompt-ui-components'
import {
  adminExportColumns,
  exportStatusLabel,
} from '../shared/components/PrivacyExport/adminExportColumns'
import {
  adminDeletionColumns,
  deletionRequestStateLabel,
} from '../shared/components/PrivacyDeletion/adminDeletionColumns'
import { PrivacyDeletionReviewDialog } from '../shared/components/PrivacyDeletion/PrivacyDeletionReviewDialog'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Download, ShieldCheck, Trash2 } from 'lucide-react'
import { useState } from 'react'

export function AdminPrivacyPage() {
  const queryClient = useQueryClient()
  const [reviewing, setReviewing] = useState<AdminPrivacyDeletionRequest | null>(null)

  const allExportsQuery = useQuery({
    queryKey: ['privacy', 'admin', 'exports'],
    queryFn: getAllExports,
  })
  const allDeletionsQuery = useQuery({
    queryKey: ['privacy', 'admin', 'deletions'],
    queryFn: getAllDeletionRequests,
    refetchInterval: (query) =>
      query.state.data?.some((r) => r.state === DeletionRequestState.in_progress) ? 3000 : false,
  })

  return (
    <div>
      <ManagementPageHeader>Privacy</ManagementPageHeader>
      <Tabs defaultValue='deletion' className='-mt-3'>
        <TabsList className='w-full'>
          <TabsTrigger value='deletion' className='flex-1 flex gap-1'>
            <Trash2 className='w-5 h-5' />
            Deletion
          </TabsTrigger>
          <TabsTrigger value='export' className='flex-1 flex gap-1'>
            <Download className='w-5 h-5' />
            Export
          </TabsTrigger>
        </TabsList>
        <TabsContent value='deletion'>
          <h2 className='text-lg font-semibold text-foreground mb-4 mt-2'>Deletion Requests</h2>
          {allDeletionsQuery.isLoading && <p>Loading...</p>}
          {allDeletionsQuery.isSuccess && (
            <PromptTable<AdminPrivacyDeletionRequest>
              data={allDeletionsQuery.data}
              columns={adminDeletionColumns}
              actions={[
                {
                  label: 'Review',
                  icon: <ShieldCheck className='w-4 h-4' />,
                  onAction: (rows) => setReviewing(rows[0]),
                  hide: (rows) =>
                    rows.length !== 1 || rows[0].state !== DeletionRequestState.pending_approval,
                },
              ]}
              filters={[
                {
                  type: 'select',
                  id: 'state',
                  label: 'State',
                  options: Object.values(DeletionRequestState),
                  optionLabel: (value) => deletionRequestStateLabel[value as DeletionRequestState],
                },
              ]}
              pageSize={20}
            />
          )}
        </TabsContent>
        <TabsContent value='export'>
          <h2 className='text-lg font-semibold text-foreground mb-4 mt-2'>Data Exports</h2>
          {allExportsQuery.isLoading && <p>Loading...</p>}
          {allExportsQuery.isSuccess && (
            <PromptTable<AdminPrivacyExport>
              data={allExportsQuery.data}
              columns={adminExportColumns}
              actions={[
                {
                  label: 'Delete',
                  icon: <Trash2 className='w-4 h-4' />,
                  onAction: async (rows) => {
                    await Promise.all(rows.map((r) => deleteExport(r.id)))
                    queryClient.invalidateQueries({ queryKey: ['privacy', 'admin', 'exports'] })
                  },
                  hide: (rows) => rows.every((r) => r.status === ExportStatus.archived),
                },
                {
                  label: 'Delete + reset rate limit',
                  icon: <Trash2 className='w-4 h-4' />,
                  onAction: async (rows) => {
                    await Promise.all(rows.map((r) => deleteExport(r.id, { resetRateLimit: true })))
                    queryClient.invalidateQueries({ queryKey: ['privacy', 'admin', 'exports'] })
                  },
                },
              ]}
              filters={[
                {
                  type: 'select',
                  id: 'status',
                  label: 'Status',
                  options: Object.values(ExportStatus),
                  optionLabel: (value) => exportStatusLabel[value as ExportStatus],
                },
              ]}
              pageSize={20}
            />
          )}
        </TabsContent>
      </Tabs>

      <PrivacyDeletionReviewDialog request={reviewing} onClose={() => setReviewing(null)} />
    </div>
  )
}
