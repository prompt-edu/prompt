export interface ActionItem {
  id: string // UUID
  coursePhaseID: string // UUID
  courseParticipationID: string // UUID
  action: string
  createdAt: Date
  author: string
}

export interface PreviousAssessment {
  coursePhaseID: string // UUID
  completedAt: string
  actionItems: ActionItem[]
}

export interface CreateActionItemRequest {
  courseParticipationID: string // UUID
  action: string
}

export interface UpdateActionItemRequest {
  id: string // UUID
  courseParticipationID: string // UUID
  action: string
}
