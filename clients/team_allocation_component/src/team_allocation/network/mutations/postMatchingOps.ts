import type { Op } from '../../interfaces/matching'
import type { VersionedRows } from '../matching/workspaceUpdates'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const postMatchingOps = async (coursePhaseID: string, ops: Op[]): Promise<VersionedRows> => {
  try {
    return (
      await teamAllocationAxiosInstance.post(
        `/team-allocation/api/course_phase/${coursePhaseID}/matching/ops`,
        { ops },
      )
    ).data
  } catch (err) {
    console.error(err)
    throw err
  }
}
