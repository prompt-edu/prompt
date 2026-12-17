import { useQuery } from '@tanstack/react-query'
import { useParams } from 'react-router-dom'
import type { TutorEvaluationResults } from '../../../interfaces/evaluationResults'
import { assessmentApi } from '../../../network/api'
import { assessmentKeys } from '../../../network/cache'

export const useGetAnonymousTutorEvaluationResults = (tutorParticipationID: string) => {
  const { phaseId } = useParams<{ phaseId: string }>()

  return useQuery<TutorEvaluationResults>({
    queryKey: assessmentKeys.results.tutorEvaluation(phaseId, tutorParticipationID),
    queryFn: () =>
      assessmentApi.evaluations.anonymousTutorResults(phaseId ?? '', tutorParticipationID),
    enabled: !!phaseId && !!tutorParticipationID,
  })
}
