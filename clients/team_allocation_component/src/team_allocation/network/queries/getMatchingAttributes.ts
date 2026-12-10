import type { AttributeDef } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getMatchingAttributes = async (coursePhaseID: string): Promise<AttributeDef[]> => {
  try {
    return (
      await teamAllocationAxiosInstance.get(
        `/team-allocation/api/course_phase/${coursePhaseID}/matching/attributes`,
      )
    ).data
  } catch (err) {
    console.error(err)
    throw err
  }
}
