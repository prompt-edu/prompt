import type { Constraint } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getConstraints = async (coursePhaseID: string): Promise<Constraint[]> => {
  try {
    return (
      await teamAllocationAxiosInstance.get(
        `/team-allocation/api/course_phase/${coursePhaseID}/matching/constraints`,
      )
    ).data
  } catch (err) {
    console.error(err)
    throw err
  }
}
