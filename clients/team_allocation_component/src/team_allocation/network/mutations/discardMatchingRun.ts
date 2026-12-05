import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const discardMatchingRun = async (coursePhaseID: string): Promise<void> => {
  try {
    await teamAllocationAxiosInstance.delete(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/run`,
    )
  } catch (err) {
    console.error(err)
    throw err
  }
}
