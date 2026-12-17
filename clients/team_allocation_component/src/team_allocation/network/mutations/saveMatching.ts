import type { SaveResult } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const saveMatching = async (coursePhaseID: string): Promise<SaveResult> => {
  return (
    await teamAllocationAxiosInstance.post(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/save`,
    )
  ).data
}
