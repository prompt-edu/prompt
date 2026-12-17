import type { ApplyResult } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const applyMatchingRun = async (
  coursePhaseID: string,
  runId: string,
  force: boolean,
): Promise<ApplyResult> => {
  return (
    await teamAllocationAxiosInstance.post(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/run/apply`,
      { runId, force },
    )
  ).data
}
