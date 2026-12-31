import type {
  ActionItem,
  CreateActionItemRequest,
  PreviousAssessment,
  UpdateActionItemRequest,
} from '../../interfaces/actionItem'
import { assessmentRequest, coursePhasePath } from '../client'

const path = (coursePhaseID: string) =>
  `${coursePhasePath(coursePhaseID)}/student-assessment/action-item`

const NO_CONTENT = 204

export const actionItems = {
  ofParticipant: (coursePhaseID: string, courseParticipationID: string): Promise<ActionItem[]> =>
    assessmentRequest.get(`${path(coursePhaseID)}/course-participation/${courseParticipationID}`),

  // 204 when the student has no finalized assessment in an earlier phase of the course.
  previousOfParticipant: async (
    coursePhaseID: string,
    courseParticipationID: string,
  ): Promise<PreviousAssessment | null> => {
    const response = await assessmentRequest.getResponse<PreviousAssessment>(
      `${path(coursePhaseID)}/course-participation/${courseParticipationID}/previous`,
    )
    return response.status === NO_CONTENT ? null : response.data
  },

  listMine: (coursePhaseID: string): Promise<ActionItem[]> =>
    assessmentRequest.get(`${path(coursePhaseID)}/my-action-items`),

  create: (coursePhaseID: string, actionItem: CreateActionItemRequest): Promise<void> =>
    assessmentRequest.post(path(coursePhaseID), actionItem),

  update: (coursePhaseID: string, actionItem: UpdateActionItemRequest): Promise<void> =>
    assessmentRequest.put(`${path(coursePhaseID)}/${actionItem.id}`, actionItem),

  remove: (coursePhaseID: string, actionItemID: string): Promise<void> =>
    assessmentRequest.del(`${path(coursePhaseID)}/${actionItemID}`),
}
