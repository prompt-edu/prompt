import { describe, expect, it } from 'vitest'
import type { Actor, Placement, RunStatus, Workspace } from '../../interfaces/matching'
import { parseEventBlock } from './matchingEvents'
import {
  applyOptimisticOps,
  applyVersionedRows,
  catchUp,
  NO_EARLY_EVENTS,
  recordEarlyEvent,
  replaceRows,
  withStartedRun,
} from './workspaceUpdates'

const placement = (id: string, rest: Partial<Placement> = {}): Placement => ({
  courseParticipationId: id,
  teamId: null,
  waitlistPosition: null,
  waitlistManual: false,
  locked: false,
  changeSource: null,
  changedBy: null,
  ...rest,
})

const workspace = (placements: Placement[], version = 3): Workspace =>
  ({
    version,
    placements,
    exclusions: [{ courseParticipationId: 'a', teamId: 't2' }],
  }) as Workspace

const rowsAt = (version: number) => ({
  version,
  placements: [],
  exclusions: [],
  unsavedChanges: 0,
  unpublishedChanges: 0,
})

const byId = (ws: Workspace) => new Map(ws.placements.map((p) => [p.courseParticipationId, p]))

describe('applyVersionedRows', () => {
  const ws = workspace([placement('a', { teamId: 't1' }), placement('b', { teamId: 't1' })])

  const rows = (version: number, placements: Placement[] = []) => ({
    version,
    placements,
    exclusions: [],
    unsavedChanges: 2,
    unpublishedChanges: 5,
  })

  it('applies the next version and replaces the rows of touched students only', () => {
    const outcome = applyVersionedRows(
      ws,
      rows(4, [placement('a', { teamId: 't3', locked: true })]),
    )
    expect(outcome.kind).toBe('applied')
    if (outcome.kind !== 'applied') return
    expect(outcome.workspace.version).toBe(4)
    expect(outcome.workspace.unsavedChanges).toBe(2)
    expect(outcome.workspace.unpublishedChanges).toBe(5)
    expect(byId(outcome.workspace).get('a')?.teamId).toBe('t3')
    expect(byId(outcome.workspace).get('b')?.teamId).toBe('t1')
    // a was touched, so its exclusions are the ones the event carries: none
    expect(outcome.workspace.exclusions).toEqual([])
  })

  it('ignores its own echo and reports a gap', () => {
    expect(applyVersionedRows(ws, rows(3)).kind).toBe('ignored')
    expect(applyVersionedRows(ws, rows(5)).kind).toBe('gap')
  })

  it('keeps exclusions of untouched students', () => {
    const next = replaceRows(ws, [placement('b')], [])
    expect(next.exclusions).toEqual([{ courseParticipationId: 'a', teamId: 't2' }])
  })
})

describe('events before the first load', () => {
  const ws = workspace([], 5)
  const ana: Actor = { userId: 'u1', name: 'Ana Lee' }
  const run = { id: 'r1', state: 'running' } as RunStatus
  const record = (...events: Parameters<typeof recordEarlyEvent>[1][]) =>
    events.reduce(recordEarlyEvent, NO_EARLY_EVENTS)

  it('needs no refetch when the load is as new as the stream', () => {
    const early = record(
      { type: 'hello', data: { version: 4, clientId: 'c' } },
      { type: 'ops', data: { ...rowsAt(5) } },
    )
    expect(catchUp(ws, early)).toEqual({ workspace: ws, stale: false })
  })

  it('refetches when the stream is ahead of the load or sent an unversioned change', () => {
    expect(catchUp(ws, record({ type: 'ops', data: rowsAt(6) })).stale).toBe(true)
    expect(
      catchUp(ws, record({ type: 'saved', data: { savedVersion: 5, lastSavedAt: '', actor: ana } }))
        .stale,
    ).toBe(true)
  })

  it('applies the latest run and presence', () => {
    const early = record(
      { type: 'presence', data: { users: [] } },
      { type: 'run', data: run },
      { type: 'presence', data: { users: [ana] } },
    )
    const caught = catchUp(ws, early)
    expect(caught.workspace).toMatchObject({ run, presence: [ana] })
    expect(caught.stale).toBe(false)
  })
})

describe('applyOptimisticOps', () => {
  const ws = workspace([
    placement('a', { teamId: 't1', locked: true }),
    placement('w1', { waitlistPosition: 1 }),
    placement('w2', { waitlistPosition: 2 }),
    placement('w3', { waitlistPosition: 3 }),
  ])

  it('keeps the lock when moving to a team and drops it in the pool', () => {
    const toTeam = byId(
      applyOptimisticOps(ws, [{ type: 'move', courseParticipationIds: ['a'], teamId: 't2' }]),
    )
    expect(toTeam.get('a')).toMatchObject({ teamId: 't2', locked: true })
    const toPool = byId(
      applyOptimisticOps(ws, [{ type: 'move', courseParticipationIds: ['a'], teamId: null }]),
    )
    expect(toPool.get('a')).toMatchObject({ teamId: null, locked: false })
  })

  it('closes the gap when a student leaves the waitlist', () => {
    const next = byId(
      applyOptimisticOps(ws, [{ type: 'move', courseParticipationIds: ['w1'], teamId: 't1' }]),
    )
    expect(next.get('w1')?.waitlistPosition).toBeNull()
    expect(next.get('w2')?.waitlistPosition).toBe(1)
    expect(next.get('w3')?.waitlistPosition).toBe(2)
  })

  it('inserts at a position and marks the move as manual', () => {
    const next = byId(
      applyOptimisticOps(ws, [{ type: 'waitlist', courseParticipationIds: ['w3'], position: 1 }]),
    )
    expect(next.get('w3')).toMatchObject({ waitlistPosition: 1, waitlistManual: true })
    expect(next.get('w1')?.waitlistPosition).toBe(2)
    expect(next.get('w2')?.waitlistPosition).toBe(3)
  })

  it('appends a team member to the waitlist and unlocks them', () => {
    const next = byId(applyOptimisticOps(ws, [{ type: 'waitlist', courseParticipationIds: ['a'] }]))
    expect(next.get('a')).toMatchObject({
      teamId: null,
      locked: false,
      waitlistPosition: 4,
      waitlistManual: false,
    })
  })

  it('locks only students in a team', () => {
    const next = byId(
      applyOptimisticOps(ws, [{ type: 'lock', courseParticipationIds: ['w1'], locked: true }]),
    )
    expect(next.get('w1')?.locked).toBe(false)
  })

  it('moves a student to the pool when their current team is excluded', () => {
    const next = applyOptimisticOps(ws, [
      { type: 'exclude', courseParticipationId: 'a', teamId: 't1', excluded: true },
    ])
    expect(byId(next).get('a')).toMatchObject({ teamId: null, locked: false })
    expect(next.exclusions).toContainEqual({ courseParticipationId: 'a', teamId: 't1' })
    const undone = applyOptimisticOps(next, [
      { type: 'exclude', courseParticipationId: 'a', teamId: 't1', excluded: false },
    ])
    expect(undone.exclusions).not.toContainEqual({ courseParticipationId: 'a', teamId: 't1' })
  })
})

describe('parseEventBlock', () => {
  it('parses a named event with JSON data', () => {
    expect(parseEventBlock('event: hello\ndata: {"version":2,"clientId":"c"}')).toEqual({
      type: 'hello',
      data: { version: 2, clientId: 'c' },
    })
  })

  it('skips heartbeats, unknown events and broken JSON', () => {
    expect(parseEventBlock(': ping')).toBeNull()
    expect(parseEventBlock('event: other\ndata: {}')).toBeNull()
    expect(parseEventBlock('event: ops\ndata: {nope')).toBeNull()
  })
})

describe('withStartedRun', () => {
  const ws = workspace([], 5)
  const running = { id: 'r2', state: 'running' } as RunStatus

  it('takes the answer for a new run', () => {
    expect(
      withStartedRun({ ...ws, run: { id: 'r1', state: 'done' } as RunStatus }, running).run,
    ).toBe(running)
  })

  it('keeps a result the stream sent before the answer', () => {
    const done = { id: 'r2', state: 'done' } as RunStatus
    expect(withStartedRun({ ...ws, run: done }, running).run).toBe(done)
  })
})
