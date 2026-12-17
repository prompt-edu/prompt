import type { PublishPreview } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getPublishPreview = async (coursePhaseID: string): Promise<PublishPreview> => {
  return (
    await teamAllocationAxiosInstance.get(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/publish/preview`,
    )
  ).data
}
