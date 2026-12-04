import type { ApplyResult } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const applyMatchingRun = async (
  coursePhaseID: string,
  runId: string,
  force: boolean,
): Promise<ApplyResult> => {
  try {
    return (
      await teamAllocationAxiosInstance.post(
        `/team-allocation/api/course_phase/${coursePhaseID}/matching/run/apply`,
        { runId, force },
      )
    ).data
  } catch (err) {
    console.error(err)
    throw err
  }
}
