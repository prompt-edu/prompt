import type { TeamWithSize } from '../../interfaces/team'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getAllTeams = async (coursePhaseID: string): Promise<TeamWithSize[]> => {
  return (
    await teamAllocationAxiosInstance.get(`/team-allocation/api/course_phase/${coursePhaseID}/team`)
  ).data.teams
}
