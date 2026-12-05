import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const deleteConstraint = async (
  coursePhaseID: string,
  constraintID: string,
): Promise<void> => {
  try {
    await teamAllocationAxiosInstance.delete(
      `/team-allocation/api/course_phase/${coursePhaseID}/matching/constraints/${constraintID}`,
    )
  } catch (err) {
    console.error(err)
    throw err
  }
}
