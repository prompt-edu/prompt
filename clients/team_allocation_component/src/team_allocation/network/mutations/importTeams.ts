import { isAxiosError } from 'axios'
import type { TeamImportResult } from '../../interfaces/team'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

export const importTeams = async (
  coursePhaseID: string,
  csv: string,
  dryRun: boolean,
): Promise<TeamImportResult> => {
  try {
    return (
      await teamAllocationAxiosInstance.post(
        `/team-allocation/api/course_phase/${coursePhaseID}/team/import`,
        { csv },
        { params: { dryRun } },
      )
    ).data
  } catch (err) {
    // Row errors are a result, whatever status they come with
    const data = isAxiosError<TeamImportResult>(err) ? err.response?.data : undefined
    if (data && Array.isArray(data.errors)) return data
    console.error(err)
    throw err
  }
}
