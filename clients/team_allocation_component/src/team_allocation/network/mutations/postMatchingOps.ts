import type { Op } from '../../interfaces/matching'
import type { VersionedRows } from '../matching/workspaceUpdates'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const postMatchingOps = async (coursePhaseID: string, ops: Op[]): Promise<VersionedRows> => {
  return (
    await teamAllocationAxiosInstance.post(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/ops`,
      { ops },
    )
  ).data
}
