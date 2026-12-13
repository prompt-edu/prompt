import type { AIProviderKeyStatus, SetAIProviderKeyRequest } from '../../interfaces/aiProviderKey'
import { assessmentRequest, coursePhasePath } from '../client'

const path = (coursePhaseID: string) => `${coursePhasePath(coursePhaseID)}/ai/provider-key`

export const aiProviderKey = {
  status: (coursePhaseID: string): Promise<AIProviderKeyStatus> =>
    assessmentRequest.get(path(coursePhaseID)),

  set: (coursePhaseID: string, request: SetAIProviderKeyRequest): Promise<AIProviderKeyStatus> =>
    assessmentRequest.put(path(coursePhaseID), request),

  remove: (coursePhaseID: string): Promise<void> => assessmentRequest.del(path(coursePhaseID)),
}
