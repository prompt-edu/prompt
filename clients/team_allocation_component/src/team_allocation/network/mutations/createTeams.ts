import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const createTeams = async (
  coursePhaseID: string,
  teamNames: string[],
  minSize: number | null = null,
  maxSize: number | null = null,
  description = '',
): Promise<void> => {
  await teamAllocationAxiosInstance.post(
    `/team-allocation/api/course_phase/${coursePhaseID}/team`,
    {
      teamNames,
      minSize,
      maxSize,
      description,
    },
  )
}
