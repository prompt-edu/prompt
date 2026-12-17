import type {
  Actor,
  Exclusion,
  Op,
  Placement,
  RunStatus,
  Workspace,
} from '../../interfaces/matching'
import type { MatchingEvent } from './matchingEvents'

export interface VersionedRows {
  version: number
  placements: Placement[]
  exclusions: Exclusion[]
  unsavedChanges: number
  unpublishedChanges: number
}

export type ApplyOutcome =
  | { kind: 'applied'; workspace: Workspace }
  | { kind: 'ignored' }
  | { kind: 'gap' }

const poolPlacement = (courseParticipationId: string): Placement => ({
  courseParticipationId,
  teamId: null,
  waitlistPosition: null,
  waitlistManual: false,
  locked: false,
  changeSource: null,
  changedBy: null,
})

/** Replaces the placement and exclusion rows of every student the rows mention. */
export const replaceRows = (
  workspace: Workspace,
  placements: Placement[],
  exclusions: Exclusion[],
): Workspace => {
  const touched = new Set([
    ...placements.map((p) => p.courseParticipationId),
    ...exclusions.map((e) => e.courseParticipationId),
  ])
  return {
    ...workspace,
    placements: workspace.placements
      .filter((p) => !touched.has(p.courseParticipationId))
      .concat(placements),
    exclusions: workspace.exclusions
      .filter((e) => !touched.has(e.courseParticipationId))
      .concat(exclusions),
  }
}

/**
 * Applies server rows by version: the next version applies, an older or equal one is our own echo,
 * anything further ahead means we missed an update and must refetch.
 */
export const applyVersionedRows = (workspace: Workspace, rows: VersionedRows): ApplyOutcome => {
  if (rows.version <= workspace.version) return { kind: 'ignored' }
  if (rows.version !== workspace.version + 1) return { kind: 'gap' }
  return {
    kind: 'applied',
    workspace: {
      ...replaceRows(workspace, rows.placements, rows.exclusions),
      version: rows.version,
      unsavedChanges: rows.unsavedChanges,
      unpublishedChanges: rows.unpublishedChanges,
    },
  }
}

/** What the stream sent before the first workspace load, folded in once it arrives. */
export interface EarlyEvents {
  version: number
  refetch: boolean
  run?: RunStatus
  presence?: Actor[]
}

export const NO_EARLY_EVENTS: EarlyEvents = { version: 0, refetch: false }

export const recordEarlyEvent = (early: EarlyEvents, event: MatchingEvent): EarlyEvents => {
  switch (event.type) {
    case 'hello':
    case 'ops':
      return { ...early, version: Math.max(early.version, event.data.version) }
    case 'run':
      return { ...early, run: event.data }
    case 'presence':
      return { ...early, presence: event.data.users }
    default:
      // workspace, saved and published may change what the load already read
      return { ...early, refetch: true }
  }
}

/**
 * Applies the latest run and presence the stream sent before the load. Any later change sends
 * another event, so this cannot hide a newer state. `stale` asks for one more fetch.
 */
export const catchUp = (
  workspace: Workspace,
  early: EarlyEvents,
): { workspace: Workspace; stale: boolean } => ({
  workspace:
    early.run || early.presence
      ? {
          ...workspace,
          run: early.run ?? workspace.run,
          presence: early.presence ?? workspace.presence,
        }
      : workspace,
  stale: early.refetch || early.version > workspace.version,
})

const renumberWaitlist = (placements: Map<string, Placement>, order: string[]) => {
  order.forEach((id, index) => {
    const placement = placements.get(id)
    if (placement) placements.set(id, { ...placement, waitlistPosition: index + 1 })
  })
}

const waitlistOrder = (placements: Map<string, Placement>): string[] =>
  [...placements.values()]
    .filter((p) => p.waitlistPosition !== null)
    .sort((a, b) => (a.waitlistPosition ?? 0) - (b.waitlistPosition ?? 0))
    .map((p) => p.courseParticipationId)

/**
 * The draft as the server will most likely return it, so the board reacts at once. The server
 * response replaces it, so this only needs to be right in the common case.
 */
export const applyOptimisticOps = (workspace: Workspace, ops: Op[]): Workspace => {
  const placements = new Map(workspace.placements.map((p) => [p.courseParticipationId, p]))
  let exclusions = workspace.exclusions
  const get = (id: string) => placements.get(id) ?? poolPlacement(id)

  for (const op of ops) {
    if (op.type === 'move') {
      const moved = new Set(op.courseParticipationIds)
      for (const id of op.courseParticipationIds) {
        const previous = get(id)
        placements.set(id, {
          ...previous,
          teamId: op.teamId,
          waitlistPosition: null,
          waitlistManual: false,
          locked: op.teamId !== null && previous.locked,
        })
      }
      renumberWaitlist(
        placements,
        waitlistOrder(placements).filter((id) => !moved.has(id)),
      )
    } else if (op.type === 'waitlist') {
      const moved = new Set(op.courseParticipationIds)
      const rest = waitlistOrder(placements).filter((id) => !moved.has(id))
      const at = op.position === undefined ? rest.length : Math.min(op.position - 1, rest.length)
      rest.splice(Math.max(at, 0), 0, ...op.courseParticipationIds)
      for (const id of op.courseParticipationIds) {
        const previous = get(id)
        placements.set(id, {
          ...previous,
          teamId: null,
          locked: false,
          waitlistPosition: 0,
          waitlistManual: op.position !== undefined || previous.waitlistManual,
        })
      }
      renumberWaitlist(placements, rest)
    } else if (op.type === 'lock') {
      for (const id of op.courseParticipationIds) {
        const previous = get(id)
        if (previous.teamId !== null) placements.set(id, { ...previous, locked: op.locked })
      }
    } else if (op.type === 'exclude') {
      const { courseParticipationId: id, teamId } = op
      exclusions = exclusions.filter(
        (e) => !(e.courseParticipationId === id && e.teamId === teamId),
      )
      if (op.excluded) {
        exclusions = [...exclusions, { courseParticipationId: id, teamId }]
        const previous = get(id)
        if (previous.teamId === teamId) {
          placements.set(id, { ...previous, teamId: null, locked: false })
        }
      }
    }
  }

  return { ...workspace, placements: [...placements.values()], exclusions }
}

/**
 * Takes the answer of starting a run unless the stream already sent news of that run: a quick run
 * can finish before the answer arrives, and the answer would then turn it back to running.
 */
export const withStartedRun = (workspace: Workspace, run: RunStatus): Workspace =>
  workspace.run?.id === run.id ? workspace : { ...workspace, run }
