import type { SuggestionEvent, SuggestionStreamResult } from '../../interfaces/actionItemSuggestion'
import { assessmentAxiosInstance, assessmentRequest, coursePhasePath } from '../client'

const path = (coursePhaseID: string) => `${coursePhasePath(coursePhaseID)}/ai`

export const actionItemSuggestions = {
  // Streams the model's answer: onProgress gets the whole raw event stream received so far, the
  // result carries the call id for the oversight events and the cited feedback item ids.
  stream: async (
    coursePhaseID: string,
    courseParticipationID: string,
    onProgress: (raw: string) => void,
  ): Promise<SuggestionStreamResult> => {
    const response = await assessmentAxiosInstance.post<string>(
      `${path(coursePhaseID)}/action-item-suggestions/course-participation/${courseParticipationID}`,
      undefined,
      {
        headers: { 'Content-Type': 'application/json' },
        responseType: 'text',
        onDownloadProgress: (progress) => {
          const request = progress.event?.target as XMLHttpRequest | undefined
          if (request?.responseText) onProgress(request.responseText)
        },
      },
    )
    return {
      raw: response.data,
      callId: response.headers['x-prompt-ai-call-id'],
      feedbackItemIds: response.headers['x-assessment-feedback-item-ids'],
    }
  },

  postEvent: (coursePhaseID: string, callID: string, event: SuggestionEvent): Promise<void> =>
    assessmentRequest.post(`${path(coursePhaseID)}/calls/${callID}/events`, event),
}
