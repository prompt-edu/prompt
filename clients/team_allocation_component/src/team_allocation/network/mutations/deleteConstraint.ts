import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const deleteConstraint = async (
  coursePhaseID: string,
  constraintID: string,
): Promise<void> => {
  await teamAllocationAxiosInstance.delete(
    `/team-allocation/api/course_phase/${coursePhaseID}/matching/constraints/${constraintID}`,
  )
}
