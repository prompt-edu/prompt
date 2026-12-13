import { useQuery } from '@tanstack/react-query'
import { useParams } from 'react-router-dom'
import type { AIProviderKeyStatus } from '../../interfaces/aiProviderKey'
import { assessmentApi } from '../../network/api'
import { assessmentKeys } from '../../network/cache'

// Only course lecturers and admins may read the status, so callers pass whether the user is one.
export const useGetAIProviderKeyStatus = (enabled: boolean) => {
  const { phaseId } = useParams<{ phaseId: string }>()

  return useQuery<AIProviderKeyStatus>({
    queryKey: assessmentKeys.aiProviderKey(phaseId),
    queryFn: () => assessmentApi.aiProviderKey.status(phaseId ?? ''),
    enabled: enabled && !!phaseId,
  })
}
