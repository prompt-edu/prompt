import { type QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useToast } from '@tumaet/prompt-ui-components'
import { useEffect, useState } from 'react'
import type { ConstraintInput, Op, Workspace } from '../../interfaces/matching'
import { teamAllocationCache } from '../cache/events'
import { teamAllocationKeys } from '../cache/keys'
import { deleteConstraint, saveConstraint } from '../mutations/saveConstraint'
import { apiErrorMessage, matchingApi } from './matchingApi'
import { type MatchingEvent, streamMatchingEvents } from './matchingEvents'
import { applyOptimisticOps, applyVersionedRows, type VersionedRows } from './workspaceUpdates'

export const matchingKeys = {
  workspace: teamAllocationKeys.matching.workspace,
  publishPreview: teamAllocationKeys.matching.publishPreview,
  ops: (phaseId: string) => ['team_allocation_matching_ops', phaseId] as const,
}

type CacheEvent = (queryClient: QueryClient, phaseId: string) => void

export type StreamStatus = 'connecting' | 'live' | 'offline'

const RECONNECT_DELAY_MS = 2000

const refreshWorkspace = (queryClient: QueryClient, phaseId: string) =>
  queryClient.invalidateQueries({ queryKey: matchingKeys.workspace(phaseId) })

const refreshWorkspaceAndPreview: CacheEvent = (queryClient, phaseId) => {
  refreshWorkspace(queryClient, phaseId)
  queryClient.invalidateQueries({ queryKey: matchingKeys.publishPreview(phaseId) })
}

const applyRows = (queryClient: QueryClient, phaseId: string, rows: VersionedRows) => {
  const current = queryClient.getQueryData<Workspace>(matchingKeys.workspace(phaseId))
  if (!current) return
  const outcome = applyVersionedRows(current, rows)
  if (outcome.kind === 'applied') {
    queryClient.setQueryData(matchingKeys.workspace(phaseId), outcome.workspace)
  } else if (outcome.kind === 'gap') {
    refreshWorkspace(queryClient, phaseId)
  }
}

const updateWorkspace = (
  queryClient: QueryClient,
  phaseId: string,
  update: (workspace: Workspace) => Workspace,
) =>
  queryClient.setQueryData<Workspace>(matchingKeys.workspace(phaseId), (workspace) =>
    workspace ? update(workspace) : workspace,
  )

export const useMatchingWorkspace = (phaseId: string) =>
  useQuery({
    queryKey: matchingKeys.workspace(phaseId),
    queryFn: () => matchingApi.getWorkspace(phaseId),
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
    let connects = 0

    const handle = (event: MatchingEvent) => {
      setStatus('live')
      switch (event.type) {
        case 'hello': {
          const local = queryClient.getQueryData<Workspace>(matchingKeys.workspace(phaseId))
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
      while (!controller.signal.aborted) {
        connects += 1
        setStatus('connecting')
        try {
          await streamMatchingEvents(phaseId, handle, controller.signal)
        } catch {
          // reconnect below
        }
        if (controller.signal.aborted) return
        setStatus('offline')
        await new Promise<void>((resolve) => {
          const timer = setTimeout(resolve, RECONNECT_DELAY_MS)
          controller.signal.addEventListener(
            'abort',
            () => {
              clearTimeout(timer)
              resolve()
            },
            { once: true },
          )
        })
      }
    }

    void connect()
    return () => controller.abort()
  }, [phaseId, queryClient])

  return status
}

export const useMatchingOps = (phaseId: string) => {
  const queryClient = useQueryClient()
  const { toast } = useToast()
  return useMutation({
    mutationKey: matchingKeys.ops(phaseId),
    mutationFn: (ops: Op[]) => matchingApi.postOps(phaseId, ops),
    onMutate: async (ops) => {
      await queryClient.cancelQueries({ queryKey: matchingKeys.workspace(phaseId) })
      updateWorkspace(queryClient, phaseId, (ws) => applyOptimisticOps(ws, ops))
    },
    onSuccess: (rows) => applyRows(queryClient, phaseId, rows),
    onError: (error) => {
      toast({
        title: 'Change not saved',
        description: apiErrorMessage(error),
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
      toast({ title: failureTitle, description: apiErrorMessage(error), variant: 'destructive' }),
  })
}

export const useStartRun = (phaseId: string) => {
  const queryClient = useQueryClient()
  const { toast } = useToast()
  return useMutation({
    mutationFn: () => matchingApi.startRun(phaseId),
    onSuccess: (run) => updateWorkspace(queryClient, phaseId, (ws) => ({ ...ws, run })),
    onError: (error) => {
      toast({
        title: 'Could not start',
        description: apiErrorMessage(error),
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
      matchingApi.applyRun(phaseId, runId, force),
    onSuccess: () => refreshWorkspace(queryClient, phaseId),
  })
}

export const useDiscardRun = (phaseId: string) =>
  useWorkspaceMutation(phaseId, () => matchingApi.discardRun(phaseId), 'Could not discard')

export const useSaveMatching = (phaseId: string) =>
  useWorkspaceMutation(
    phaseId,
    () => matchingApi.save(phaseId),
    'Could not save',
    teamAllocationCache.matchingSaved,
  )

export const usePublishPreview = (phaseId: string, enabled: boolean) =>
  useQuery({
    queryKey: matchingKeys.publishPreview(phaseId),
    queryFn: () => matchingApi.getPublishPreview(phaseId),
    enabled: enabled && phaseId !== '',
  })

export const usePublishMatching = (phaseId: string) =>
  useWorkspaceMutation(
    phaseId,
    (sendMail: boolean) => matchingApi.publish(phaseId, sendMail),
    'Could not publish',
    teamAllocationCache.matchingPublished,
  )

export const useCloseWaitlist = (phaseId: string) =>
  useWorkspaceMutation(
    phaseId,
    () => matchingApi.closeWaitlist(phaseId),
    'Could not close',
    (queryClient, id) => {
      refreshWorkspaceAndPreview(queryClient, id)
      teamAllocationCache.waitlistClosed(queryClient, id)
    },
  )

export const useSaveConstraint = (phaseId: string) =>
  useWorkspaceMutation(
    phaseId,
    ({ id, input }: { id?: string; input: ConstraintInput }) => saveConstraint(phaseId, input, id),
    'Constraint not saved',
    teamAllocationCache.constraintsChanged,
  )

export const useDeleteConstraint = (phaseId: string) =>
  useWorkspaceMutation(
    phaseId,
    (id: string) => deleteConstraint(phaseId, id),
    'Constraint not deleted',
    teamAllocationCache.constraintsChanged,
  )
