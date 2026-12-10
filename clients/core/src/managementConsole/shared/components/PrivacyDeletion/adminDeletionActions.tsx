import { type AdminPrivacyDeletionRequest, DeletionRequestStatus } from '@core/interfaces/privacy'
import { coreApi } from '@core/network/api'
import { coreCache } from '@core/network/cache'
import type { QueryClient } from '@tanstack/react-query'
import type { RowAction, useToast } from '@tumaet/prompt-ui-components'
import { RefreshCw, ShieldCheck } from 'lucide-react'

interface PassedDeps {
  onReview: (request: AdminPrivacyDeletionRequest) => void
  queryClient: QueryClient
  toast: ReturnType<typeof useToast>['toast']
}

export function getAdminDeletionActions({
  onReview,
  queryClient,
  toast,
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
        const results = await Promise.allSettled(
          rows.map((r) => coreApi.privacy.retryDeletion(r.id)),
        )
        coreCache.privacyDeletionsChanged(queryClient)
        const failed = results.filter((r) => r.status === 'rejected').length
        if (failed > 0) {
          toast({
            title: `Failed to retry ${failed} of ${rows.length} deletion requests`,
            variant: 'destructive',
          })
        }
      },
      hide: (rows) => rows.some((r) => r.status !== DeletionRequestStatus.failed || !r.retryable),
    },
  ]
}
