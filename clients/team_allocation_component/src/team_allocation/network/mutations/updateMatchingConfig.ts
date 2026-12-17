import type { MatchingConfig, MatchingConfigInput } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const updateMatchingConfig = async (
  coursePhaseID: string,
  config: MatchingConfigInput,
): Promise<MatchingConfig> => {
  return (
    await teamAllocationAxiosInstance.put(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/config`,
      config,
    )
  ).data
}
