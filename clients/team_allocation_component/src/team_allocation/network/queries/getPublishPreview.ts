import type { PublishPreview } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getPublishPreview = async (coursePhaseID: string): Promise<PublishPreview> => {
  try {
    return (
      await teamAllocationAxiosInstance.get(
        `/team-allocation/api/course_phase/${coursePhaseID}/matching/publish/preview`,
      )
    ).data
  } catch (err) {
    console.error(err)
    throw err
  }
}
