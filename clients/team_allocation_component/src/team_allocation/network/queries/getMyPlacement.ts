import type { MyPlacement } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getMyPlacement = async (coursePhaseID: string): Promise<MyPlacement> => {
  try {
    return (
      await teamAllocationAxiosInstance.get(
        `/team-allocation/api/course_phase/${coursePhaseID}/matching/me`,
      )
    ).data
  } catch (err) {
    console.error(err)
    throw err
  }
}
