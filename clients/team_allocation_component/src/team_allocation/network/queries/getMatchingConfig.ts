import type { MatchingConfig } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getMatchingConfig = async (coursePhaseID: string): Promise<MatchingConfig> => {
  return (
    await teamAllocationAxiosInstance.get(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/config`,
    )
  ).data
}
