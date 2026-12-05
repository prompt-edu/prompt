import type { RunStatus } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const startMatchingRun = async (coursePhaseID: string): Promise<RunStatus> => {
  try {
    return (
      await teamAllocationAxiosInstance.post(
        `/team-allocation/api/course_phase/${coursePhaseID}/matching/run`,
      )
    ).data
  } catch (err) {
    console.error(err)
    throw err
  }
}
