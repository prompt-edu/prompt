import { env, parseURL } from '@tumaet/prompt-shared-state'
import type { Actor, RunStatus } from '../../interfaces/matching'
import { matchingPath } from './matchingApi'
import type { VersionedRows } from './workspaceUpdates'

export interface OpsEvent extends VersionedRows {
  actor?: Actor
}

export type WorkspaceReason = 'applied' | 'constraints' | 'teams' | 'config' | 'reset'

export type MatchingEvent =
  | { type: 'hello'; data: { version: number; clientId: string } }
  | { type: 'ops'; data: OpsEvent }
  | { type: 'workspace'; data: { version: number; reason: WorkspaceReason } }
  | { type: 'presence'; data: { users: Actor[] } }
  | { type: 'run'; data: RunStatus }
  | { type: 'saved'; data: { savedVersion: number; lastSavedAt: string; actor: Actor } }
  | { type: 'published'; data: { lastPublishedAt: string; actor: Actor } }

const EVENT_TYPES = new Set(['hello', 'ops', 'workspace', 'presence', 'run', 'saved', 'published'])

// The server pings every 20 s, so a silent stream after this long is dead
export const HEARTBEAT_TIMEOUT_MS = 45_000

/** Parses one SSE block (lines up to a blank line). Comments like `: ping` yield null. */
export const parseEventBlock = (block: string): MatchingEvent | null => {
  let type = 'message'
  const data: string[] = []
  for (const line of block.split('\n')) {
    if (line.startsWith('event:')) type = line.slice(6).trim()
    else if (line.startsWith('data:')) data.push(line.slice(5).trimStart())
  }
  if (!data.length || !EVENT_TYPES.has(type)) return null
  try {
    return { type, data: JSON.parse(data.join('\n')) } as MatchingEvent
  } catch {
    return null
  }
}

const eventsURL = (phaseId: string): string =>
  `${parseURL(env.TEAM_ALLOCATION_HOST ?? '').replace(/\/$/, '')}${matchingPath(phaseId)}/events`

/**
 * Reads the matching event stream until it ends, fails, goes silent or `signal` aborts. Reads the
 * token on every call, so a reconnect always uses the fresh one.
 */
export const streamMatchingEvents = async (
  phaseId: string,
  onEvent: (event: MatchingEvent) => void,
  signal: AbortSignal,
): Promise<void> => {
  const controller = new AbortController()
  const abort = () => controller.abort()
  signal.addEventListener('abort', abort, { once: true })
  let silence: ReturnType<typeof setTimeout> | undefined
  const resetSilence = () => {
    clearTimeout(silence)
    silence = setTimeout(abort, HEARTBEAT_TIMEOUT_MS)
  }

  try {
    resetSilence()
    const response = await fetch(eventsURL(phaseId), {
      headers: {
        Accept: 'text/event-stream',
        Authorization: `Bearer ${localStorage.getItem('jwt_token') ?? ''}`,
      },
      signal: controller.signal,
    })
    if (!response.ok || !response.body)
      throw new Error(`Matching stream failed: ${response.status}`)

    const reader = response.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ''
    while (!controller.signal.aborted) {
      const { done, value } = await reader.read()
      if (done) break
      resetSilence()
      buffer += decoder.decode(value, { stream: true }).replace(/\r\n/g, '\n')
      let boundary = buffer.indexOf('\n\n')
      while (boundary >= 0) {
        const event = parseEventBlock(buffer.slice(0, boundary))
        if (event) onEvent(event)
        buffer = buffer.slice(boundary + 2)
        boundary = buffer.indexOf('\n\n')
      }
    }
  } finally {
    clearTimeout(silence)
    signal.removeEventListener('abort', abort)
  }
}
