import type { MatchingConfig } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getMatchingConfig = async (coursePhaseID: string): Promise<MatchingConfig> => {
  try {
    return (
      await teamAllocationAxiosInstance.get(
        `/team-allocation/api/course_phase/${coursePhaseID}/matching/config`,
      )
    ).data
  } catch (err) {
    console.error(err)
    throw err
  }
}
