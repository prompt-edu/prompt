import { type QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useToast } from '@tumaet/prompt-ui-components'
import { useEffect, useState } from 'react'
import type { ConstraintInput, Op, Workspace } from '../../interfaces/matching'
import { isNotFound, serverErrorMessage } from '../../utils/serverError'
import { teamAllocationCache } from '../cache/events'
import { teamAllocationKeys } from '../cache/keys'
import { applyMatchingRun } from '../mutations/applyMatchingRun'
import { closeWaitlist } from '../mutations/closeWaitlist'
import { deleteConstraint } from '../mutations/deleteConstraint'
import { discardMatchingRun } from '../mutations/discardMatchingRun'
import { postMatchingOps } from '../mutations/postMatchingOps'
import { publishMatching } from '../mutations/publishMatching'
import { saveConstraint } from '../mutations/saveConstraint'
import { saveMatching } from '../mutations/saveMatching'
import { startMatchingRun } from '../mutations/startMatchingRun'
import { getMatchingWorkspace } from '../queries/getMatchingWorkspace'
import { getPublishPreview } from '../queries/getPublishPreview'
import { type MatchingEvent, streamMatchingEvents } from './matchingEvents'
import {
  applyOptimisticOps,
  applyVersionedRows,
  catchUp,
  type EarlyEvents,
  NO_EARLY_EVENTS,
  recordEarlyEvent,
  type VersionedRows,
  withStartedRun,
} from './workspaceUpdates'

type CacheEvent = (queryClient: QueryClient, phaseId: string) => void

export type StreamStatus = 'connecting' | 'live' | 'offline'

const RECONNECT_DELAY_MS = 2000

const refreshWorkspace = (queryClient: QueryClient, phaseId: string) =>
  queryClient.invalidateQueries({ queryKey: teamAllocationKeys.matching.workspace(phaseId) })

const refreshWorkspaceAndPreview: CacheEvent = (queryClient, phaseId) => {
  refreshWorkspace(queryClient, phaseId)
  queryClient.invalidateQueries({ queryKey: teamAllocationKeys.matching.publishPreview(phaseId) })
}

const applyRows = (queryClient: QueryClient, phaseId: string, rows: VersionedRows) => {
  const current = queryClient.getQueryData<Workspace>(
    teamAllocationKeys.matching.workspace(phaseId),
  )
  if (!current) return
  const outcome = applyVersionedRows(current, rows)
  if (outcome.kind === 'applied') {
    queryClient.setQueryData(teamAllocationKeys.matching.workspace(phaseId), outcome.workspace)
  } else if (outcome.kind === 'gap') {
    refreshWorkspace(queryClient, phaseId)
  }
}

const updateWorkspace = (
  queryClient: QueryClient,
  phaseId: string,
  update: (workspace: Workspace) => Workspace,
) =>
  queryClient.setQueryData<Workspace>(
    teamAllocationKeys.matching.workspace(phaseId),
    (workspace) => (workspace ? update(workspace) : workspace),
  )

export const useMatchingWorkspace = (phaseId: string) =>
  useQuery({
    queryKey: teamAllocationKeys.matching.workspace(phaseId),
    queryFn: () => getMatchingWorkspace(phaseId),
    enabled: phaseId !== '',
    // The event stream keeps it current
    refetchOnWindowFocus: false,
  })

/** Keeps the workspace live through the event stream and reconnects with a fresh token. */
export const useMatchingEvents = (phaseId: string): StreamStatus => {
  const queryClient = useQueryClient()
  const [status, setStatus] = useState<StreamStatus>('connecting')

  useEffect(() => {
    if (!phaseId) return
    const controller = new AbortController()
    const key = teamAllocationKeys.matching.workspace(phaseId)
    let connects = 0
    let received = false
    // Events can arrive before the first load, and that load may already be older than them
    let early: EarlyEvents | null = queryClient.getQueryData(key) ? null : NO_EARLY_EVENTS

    const flushEarly = () => {
      if (!early) return
      const loaded = queryClient.getQueryData<Workspace>(key)
      if (!loaded) return
      const caught = catchUp(loaded, early)
      early = null
      unsubscribe()
      if (caught.workspace !== loaded) queryClient.setQueryData(key, caught.workspace)
      if (caught.stale) refreshWorkspace(queryClient, phaseId)
    }
    const unsubscribe = queryClient.getQueryCache().subscribe(flushEarly)

    const handle = (event: MatchingEvent) => {
      received = true
      setStatus('live')
      flushEarly()
      if (early) {
        early = recordEarlyEvent(early, event)
        // Keys besides the workspace still need their invalidation
        if (event.type === 'saved') teamAllocationCache.matchingSaved(queryClient, phaseId)
        if (event.type === 'published') teamAllocationCache.matchingPublished(queryClient, phaseId)
        return
      }
      switch (event.type) {
        case 'hello': {
          const local = queryClient.getQueryData<Workspace>(key)
          // After a reconnect we may have missed runs or presence changes, which carry no version
          if (connects > 1 || (local && local.version !== event.data.version)) {
            refreshWorkspace(queryClient, phaseId)
          }
          break
        }
        case 'ops':
          applyRows(queryClient, phaseId, event.data)
          break
        case 'presence':
          updateWorkspace(queryClient, phaseId, (ws) => ({ ...ws, presence: event.data.users }))
          break
        case 'run':
          updateWorkspace(queryClient, phaseId, (ws) => ({ ...ws, run: event.data }))
          break
        case 'workspace':
          refreshWorkspaceAndPreview(queryClient, phaseId)
          break
        case 'saved':
          teamAllocationCache.matchingSaved(queryClient, phaseId)
          break
        case 'published':
          teamAllocationCache.matchingPublished(queryClient, phaseId)
          break
      }
    }

    const connect = async () => {
      let renew = false
      while (!controller.signal.aborted) {
        connects += 1
        if (!renew) setStatus('connecting')
        received = false
        renew = false
        try {
          await streamMatchingEvents(phaseId, handle, controller.signal)
          // The server ends the stream when the token expires, so reconnect at once with the fresh one
          renew = received
        } catch {
          // reconnect below
        }
        if (controller.signal.aborted) return
        if (renew) continue
        setStatus('offline')
        await new Promise<void>((resolve) => {
          const done = () => {
            clearTimeout(timer)
            controller.signal.removeEventListener('abort', done)
            resolve()
          }
          const timer = setTimeout(done, RECONNECT_DELAY_MS)
          controller.signal.addEventListener('abort', done, { once: true })
        })
      }
    }

    void connect()
    return () => {
      unsubscribe()
      controller.abort()
    }
  }, [phaseId, queryClient])

  return status
}

export const useMatchingOps = (phaseId: string) => {
  const queryClient = useQueryClient()
  const { toast } = useToast()
  return useMutation({
    mutationKey: teamAllocationKeys.matching.ops(phaseId),
    mutationFn: (ops: Op[]) => postMatchingOps(phaseId, ops),
    onMutate: async (ops) => {
      const key = teamAllocationKeys.matching.workspace(phaseId)
      // A refetch landing now would drop the optimistic rows, so cancel it and fetch again after
      const refetch = queryClient.isFetching({ queryKey: key }) > 0
      await queryClient.cancelQueries({ queryKey: key })
      updateWorkspace(queryClient, phaseId, (ws) => applyOptimisticOps(ws, ops))
      return { refetch }
    },
    onSuccess: (rows) => applyRows(queryClient, phaseId, rows),
    onSettled: (_rows, _error, _ops, context) => {
      if (context?.refetch) refreshWorkspace(queryClient, phaseId)
    },
    onError: (error) => {
      toast({
        title: 'Change not saved',
        description: serverErrorMessage(error),
        variant: 'destructive',
      })
      refreshWorkspace(queryClient, phaseId)
    },
  })
}

/** A workspace-wide action: refreshes what it changed afterwards and reports failures. */
const useWorkspaceMutation = <TInput, TResult>(
  phaseId: string,
  mutationFn: (input: TInput) => Promise<TResult>,
  failureTitle: string,
  changed: CacheEvent = refreshWorkspaceAndPreview,
) => {
  const queryClient = useQueryClient()
  const { toast } = useToast()
  return useMutation({
    mutationFn,
    onSuccess: () => changed(queryClient, phaseId),
    onError: (error) =>
      toast({
        title: failureTitle,
        description: serverErrorMessage(error),
        variant: 'destructive',
      }),
  })
}

export const useStartRun = (phaseId: string) => {
  const queryClient = useQueryClient()
  const { toast } = useToast()
  return useMutation({
    mutationFn: () => startMatchingRun(phaseId),
    onSuccess: (run) => updateWorkspace(queryClient, phaseId, (ws) => withStartedRun(ws, run)),
    onError: (error) => {
      toast({
        title: 'Could not start',
        description: serverErrorMessage(error),
        variant: 'destructive',
      })
      refreshWorkspace(queryClient, phaseId)
    },
  })
}

// Errors stay with the caller: a stale proposal asks for confirmation instead of a toast
export const useApplyRun = (phaseId: string) => {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ runId, force }: { runId: string; force: boolean }) =>
      applyMatchingRun(phaseId, runId, force),
    onSuccess: () => refreshWorkspace(queryClient, phaseId),
  })
}

export const useDiscardRun = (phaseId: string) =>
  useWorkspaceMutation(phaseId, () => discardMatchingRun(phaseId), 'Could not discard')

export const useSaveMatching = (phaseId: string) =>
  useWorkspaceMutation(
    phaseId,
    () => saveMatching(phaseId),
    'Could not save',
    teamAllocationCache.matchingSaved,
  )

export const usePublishPreview = (phaseId: string, enabled: boolean) =>
  useQuery({
    queryKey: teamAllocationKeys.matching.publishPreview(phaseId),
    queryFn: () => getPublishPreview(phaseId),
    enabled: enabled && phaseId !== '',
  })

export const usePublishMatching = (phaseId: string) =>
  useWorkspaceMutation(
    phaseId,
    (sendMail: boolean) => publishMatching(phaseId, sendMail),
    'Could not publish',
    teamAllocationCache.matchingPublished,
  )

export const useCloseWaitlist = (phaseId: string) =>
  useWorkspaceMutation(
    phaseId,
    () => closeWaitlist(phaseId),
    'Could not close',
    (queryClient, id) => {
      refreshWorkspaceAndPreview(queryClient, id)
      teamAllocationCache.waitlistClosed(queryClient, id)
    },
  )

export const useSaveConstraint = (phaseId: string) => {
  const queryClient = useQueryClient()
  const { toast } = useToast()
  return useMutation({
    mutationFn: ({ id, input }: { id?: string; input: ConstraintInput }) =>
      saveConstraint(phaseId, input, id),
    onSuccess: () => teamAllocationCache.constraintsChanged(queryClient, phaseId),
    onError: (error) => {
      if (!isNotFound(error)) {
        toast({
          title: 'Constraint not saved',
          description: serverErrorMessage(error),
          variant: 'destructive',
        })
        return
      }
      toast({ title: 'This constraint was deleted', variant: 'destructive' })
      teamAllocationCache.constraintsChanged(queryClient, phaseId)
    },
  })
}

export const useDeleteConstraint = (phaseId: string) =>
  useWorkspaceMutation(
    phaseId,
    (id: string) => deleteConstraint(phaseId, id),
    'Constraint not deleted',
    teamAllocationCache.constraintsChanged,
  )
