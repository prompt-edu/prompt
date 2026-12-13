// What the reviewer did with an AI suggestion, recorded on the AI call for human oversight.
export type SuggestionEventType = 'shown' | 'accepted' | 'edited' | 'rejected'

export interface SuggestionEvent {
  type: SuggestionEventType
  // Required for an edit: how far the added action item is from the suggestion, in characters.
  editDistance?: number
}

export interface SuggestionStreamResult {
  raw: string
  callId?: string
  // The feedback item ids of [F1] to [Fn], comma-separated.
  feedbackItemIds?: string
}
