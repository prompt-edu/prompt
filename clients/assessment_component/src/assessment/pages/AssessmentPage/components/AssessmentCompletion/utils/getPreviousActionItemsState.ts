import type { PreviousAssessment } from '../../../../../interfaces/actionItem'

export type PreviousActionItemsState =
  | { kind: 'loading' }
  | { kind: 'failed' }
  | { kind: 'none' }
  | { kind: 'present'; previousAssessment: PreviousAssessment }

interface PreviousAssessmentQuery {
  isPending: boolean
  isError: boolean
  data: PreviousAssessment | null | undefined
}

export const getPreviousActionItemsState = ({
  isPending,
  isError,
  data,
}: PreviousAssessmentQuery): PreviousActionItemsState => {
  if (isError) return { kind: 'failed' }
  if (isPending) return { kind: 'loading' }
  return data ? { kind: 'present', previousAssessment: data } : { kind: 'none' }
}
