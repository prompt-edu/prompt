import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const updateTeam = async (
  coursePhaseID: string,
  teamID: string,
  newTeamName: string,
  minSize: number | null,
  maxSize: number | null,
  description: string,
): Promise<void> => {
  try {
    await teamAllocationAxiosInstance.put(
      `/team-allocation/api/course_phase/${coursePhaseID}/team/${teamID}`,
      { newTeamName, minSize, maxSize, description },
    )
  } catch (err) {
    console.error(err)
    throw err
  }
}
