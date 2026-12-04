import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const closeWaitlist = async (coursePhaseID: string): Promise<{ failed: number }> => {
  try {
    return (
      await teamAllocationAxiosInstance.post(
        `/team-allocation/api/course_phase/${coursePhaseID}/matching/waitlist/close`,
      )
    ).data
  } catch (err) {
    console.error(err)
    throw err
  }
}
