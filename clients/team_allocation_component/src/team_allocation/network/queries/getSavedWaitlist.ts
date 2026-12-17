import type { SavedWaitlistEntry } from '../../interfaces/waitlist'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getSavedWaitlist = async (coursePhaseID: string): Promise<SavedWaitlistEntry[]> => {
  return (
    await teamAllocationAxiosInstance.get(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/waitlist`,
    )
  ).data
}
