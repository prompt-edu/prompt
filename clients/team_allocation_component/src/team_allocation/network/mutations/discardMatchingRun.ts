import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const discardMatchingRun = async (coursePhaseID: string): Promise<void> => {
  await teamAllocationAxiosInstance.delete(
    `/team-allocation/api/course_phase/${coursePhaseID}/matching/run`,
  )
}
