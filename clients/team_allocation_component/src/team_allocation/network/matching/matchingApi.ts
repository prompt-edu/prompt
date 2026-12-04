import { isAxiosError } from 'axios'
import type {
  ApplyResult,
  Op,
  PublishPreview,
  PublishResult,
  RunStatus,
  Workspace,
} from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'
import type { VersionedRows } from './workspaceUpdates'

export interface SaveResult {
  savedVersion: number
  lastSavedAt: string
  allocations: number
  waitlist: number
}

export const matchingPath = (phaseId: string) =>
  `/team-allocation/api/course_phase/${phaseId}/matching`

const api = teamAllocationAxiosInstance

export const matchingApi = {
  getWorkspace: async (phaseId: string): Promise<Workspace> =>
    (await api.get<Workspace>(`${matchingPath(phaseId)}/workspace`)).data,

  postOps: async (phaseId: string, ops: Op[]): Promise<VersionedRows> =>
    (await api.post<VersionedRows>(`${matchingPath(phaseId)}/ops`, { ops })).data,

  startRun: async (phaseId: string): Promise<RunStatus> =>
    (await api.post<RunStatus>(`${matchingPath(phaseId)}/run`)).data,

  applyRun: async (phaseId: string, runId: string, force: boolean): Promise<ApplyResult> =>
    (await api.post<ApplyResult>(`${matchingPath(phaseId)}/run/apply`, { runId, force })).data,

  discardRun: async (phaseId: string): Promise<void> => {
    await api.delete(`${matchingPath(phaseId)}/run`)
  },

  save: async (phaseId: string): Promise<SaveResult> =>
    (await api.post<SaveResult>(`${matchingPath(phaseId)}/save`)).data,

  getPublishPreview: async (phaseId: string): Promise<PublishPreview> =>
    (await api.get<PublishPreview>(`${matchingPath(phaseId)}/publish/preview`)).data,

  publish: async (phaseId: string, sendMail: boolean): Promise<PublishResult> =>
    (await api.post<PublishResult>(`${matchingPath(phaseId)}/publish`, { sendMail })).data,

  closeWaitlist: async (phaseId: string): Promise<{ failed: number }> =>
    (await api.post<{ failed: number }>(`${matchingPath(phaseId)}/waitlist/close`)).data,
}

/** The `{ error }` message of a failed request, or a generic text. */
export const apiErrorMessage = (error: unknown): string => {
  if (isAxiosError<{ error?: string }>(error) && error.response?.data?.error) {
    return error.response.data.error
  }
  return error instanceof Error ? error.message : 'Something went wrong.'
}

export const isNotFound = (error: unknown): boolean =>
  isAxiosError(error) && error.response?.status === 404

export const isConflict = (error: unknown, message: string): boolean =>
  isAxiosError<{ error?: string }>(error) &&
  error.response?.status === 409 &&
  error.response.data?.error === message
