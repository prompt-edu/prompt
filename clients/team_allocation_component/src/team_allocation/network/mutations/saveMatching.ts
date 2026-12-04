import type { SaveResult } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const saveMatching = async (coursePhaseID: string): Promise<SaveResult> => {
  try {
    return (
      await teamAllocationAxiosInstance.post(
        `/team-allocation/api/course_phase/${coursePhaseID}/matching/save`,
      )
    ).data
  } catch (err) {
    console.error(err)
    throw err
  }
}
