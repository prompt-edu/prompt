import type { AttributeDef } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getMatchingAttributes = async (coursePhaseID: string): Promise<AttributeDef[]> => {
  return (
    await teamAllocationAxiosInstance.get(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/attributes`,
    )
  ).data
}
