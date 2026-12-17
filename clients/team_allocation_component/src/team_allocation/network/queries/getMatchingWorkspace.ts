import type { Workspace } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getMatchingWorkspace = async (coursePhaseID: string): Promise<Workspace> => {
  return (
    await teamAllocationAxiosInstance.get(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/workspace`,
    )
  ).data
}
