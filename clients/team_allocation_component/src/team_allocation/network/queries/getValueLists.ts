import type { ValueList } from '../../interfaces/matching'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const getValueLists = async (coursePhaseID: string): Promise<ValueList[]> => {
  try {
    return (
      await teamAllocationAxiosInstance.get(
        `/team-allocation/api/course_phase/${coursePhaseID}/matching/value-lists`,
      )
    ).data
  } catch (err) {
    console.error(err)
    throw err
  }
}
