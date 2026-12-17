import type { PublishResult } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const publishMatching = async (
  coursePhaseID: string,
  sendMail: boolean,
): Promise<PublishResult> => {
  return (
    await teamAllocationAxiosInstance.post(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/publish`,
      { sendMail },
    )
  ).data
}
