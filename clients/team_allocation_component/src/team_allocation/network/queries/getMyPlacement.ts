import type { MyPlacement } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getMyPlacement = async (coursePhaseID: string): Promise<MyPlacement> => {
  return (
    await teamAllocationAxiosInstance.get(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/me`,
    )
  ).data
}
