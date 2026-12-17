import type { ValueList, ValueListInput } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

const valueListsURL = (coursePhaseID: string) =>
  `/team-allocation/api/course_phase/${coursePhaseID}/matching/value-lists`

// Creates the list without an id, updates it otherwise
export const saveValueList = async (
  coursePhaseID: string,
  list: ValueListInput,
  valueListID?: string,
): Promise<ValueList> => {
  return (
    valueListID
      ? await teamAllocationAxiosInstance.put(
          `${valueListsURL(coursePhaseID)}/${valueListID}`,
          list,
        )
      : await teamAllocationAxiosInstance.post(valueListsURL(coursePhaseID), list)
  ).data
}

export const deleteValueList = async (
  coursePhaseID: string,
  valueListID: string,
): Promise<void> => {
  await teamAllocationAxiosInstance.delete(`${valueListsURL(coursePhaseID)}/${valueListID}`)
}
