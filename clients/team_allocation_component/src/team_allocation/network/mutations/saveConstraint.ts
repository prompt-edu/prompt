import type { Constraint, ConstraintInput } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

const constraintsURL = (coursePhaseID: string) =>
  `/team-allocation/api/course_phase/${coursePhaseID}/matching/constraints`

// Creates the constraint without an id, updates it otherwise
export const saveConstraint = async (
  coursePhaseID: string,
  constraint: ConstraintInput,
  constraintID?: string,
): Promise<Constraint> => {
  try {
    return (
      constraintID
        ? await teamAllocationAxiosInstance.put(
            `${constraintsURL(coursePhaseID)}/${constraintID}`,
            constraint,
          )
        : await teamAllocationAxiosInstance.post(constraintsURL(coursePhaseID), constraint)
    ).data
  } catch (err) {
    console.error(err)
    throw err
  }
}

export const deleteConstraint = async (
  coursePhaseID: string,
  constraintID: string,
): Promise<void> => {
  try {
    await teamAllocationAxiosInstance.delete(`${constraintsURL(coursePhaseID)}/${constraintID}`)
  } catch (err) {
    console.error(err)
    throw err
  }
}
