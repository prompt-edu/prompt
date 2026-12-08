import { type AdminPrivacyDeletionRequest, DeletionRequestStatus } from '@core/interfaces/privacy'
import { coreApi } from '@core/network/api'
import { coreCache } from '@core/network/cache'
import type { QueryClient } from '@tanstack/react-query'
import type { RowAction } from '@tumaet/prompt-ui-components'
import { RefreshCw, ShieldCheck } from 'lucide-react'

interface PassedDeps {
  onReview: (request: AdminPrivacyDeletionRequest) => void
  queryClient: QueryClient
}

export function getAdminDeletionActions({
  onReview,
  queryClient,
}: PassedDeps): RowAction<AdminPrivacyDeletionRequest>[] {
  return [
    {
      label: 'Review',
      icon: <ShieldCheck className='w-4 h-4' />,
      onAction: (rows) => onReview(rows[0]),
      hide: (rows) =>
        rows.length !== 1 || rows[0].status !== DeletionRequestStatus.pending_approval,
    },
    {
      label: 'Retry',
      icon: <RefreshCw className='w-4 h-4' />,
      onAction: async (rows) => {
        await Promise.allSettled(rows.map((r) => coreApi.privacy.retryDeletion(r.id)))
        coreCache.privacyDeletionsChanged(queryClient)
      },
      hide: (rows) => rows.some((r) => r.status !== DeletionRequestStatus.failed),
    },
  ]
}
