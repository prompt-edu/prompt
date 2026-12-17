import type { Constraint } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getConstraints = async (coursePhaseID: string): Promise<Constraint[]> => {
  return (
    await teamAllocationAxiosInstance.get(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/constraints`,
    )
  ).data
}
