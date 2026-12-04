import { create } from 'zustand'
import type { Rule } from '../utils/constraints'

export type Density = 'cards' | 'compact' | 'table'
export type BottomTab = 'students' | 'waitlist' | 'statistics'

export type MatchingDialog =
  | { type: 'constraints' }
  | { type: 'builder'; teamId?: string; constraintId?: string }
  | { type: 'distribute' }
  | { type: 'save' }
  | { type: 'publish' }
  | null

/** Hovering an open constraint chip of a column highlights who counts for it. */
export interface Highlight {
  teamId: string
  rule: Rule
}

export interface HoverCard {
  studentId: string
  teamId: string
  anchor: DOMRect
}

interface MatchingUiState {
  density: Density
  search: string
  onlyOpen: boolean
  /** Search of the bottom panel lists. */
  poolSearch: string
  bottomTab: BottomTab
  bottomOpen: boolean
  metric: string
  highlight: Highlight | null
  hoverCard: HoverCard | null
  detailStudentId: string | null
  moveStudentId: string | null
  dialog: MatchingDialog
  /** The server keeps a failed run until the next one, so hiding its banner is local. */
  dismissedRunId: string | null
  set: (patch: Partial<Omit<MatchingUiState, 'set' | 'reset'>>) => void
  /** Closes everything that belongs to one visit of the page. */
  reset: () => void
}

export const useMatchingUiStore = create<MatchingUiState>((set) => ({
  density: 'cards',
  search: '',
  onlyOpen: false,
  poolSearch: '',
  bottomTab: 'students',
  bottomOpen: true,
  metric: '',
  highlight: null,
  hoverCard: null,
  detailStudentId: null,
  moveStudentId: null,
  dialog: null,
  dismissedRunId: null,
  set: (patch) => set(patch),
  reset: () =>
    set({
      search: '',
      onlyOpen: false,
      poolSearch: '',
      highlight: null,
      hoverCard: null,
      detailStudentId: null,
      moveStudentId: null,
      dialog: null,
      dismissedRunId: null,
    }),
}))
