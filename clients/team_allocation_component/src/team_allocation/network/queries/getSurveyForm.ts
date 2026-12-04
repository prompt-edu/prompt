import { isAxiosError } from 'axios'
import type { SurveyForm } from '../../interfaces/surveyForm'
import { teamAllocationAxiosInstance } from '../teamAllocationServerConfig'

// null when there is no form to show: the survey has not started (400), or it is off or has no
// timeframe yet (404)
export const getSurveyForm = async (coursePhaseID: string): Promise<SurveyForm | null> => {
  try {
    return (
      await teamAllocationAxiosInstance.get(
        `/team-allocation/api/course_phase/${coursePhaseID}/survey/form`,
      )
    ).data
  } catch (err) {
    const status = isAxiosError(err) ? err.response?.status : undefined
    if (status === 400 || status === 404) {
      return null
    }
    console.error(err)
    throw err
  }
}
