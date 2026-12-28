import { useQuery } from '@tanstack/react-query'
import { useParams } from 'react-router-dom'
import type { PreviousAssessment } from '../../interfaces/actionItem'
import { assessmentApi } from '../../network/api'
import { assessmentKeys } from '../../network/cache'

export const useGetPreviousAssessment = () => {
  const { phaseId, courseParticipationID } = useParams<{
    phaseId: string
    courseParticipationID: string
  }>()

  return useQuery<PreviousAssessment | null>({
    queryKey: assessmentKeys.actionItems.previousOfParticipant(phaseId, courseParticipationID),
    queryFn: () =>
      assessmentApi.actionItems.previousOfParticipant(phaseId ?? '', courseParticipationID ?? ''),
    enabled: !!phaseId && !!courseParticipationID,
  })
}
