import { mapNumberToScoreLevel } from '@tumaet/prompt-shared-state'
import { getStudentName } from '@tumaet/prompt-ui-components'
import type { CategoryWithCompetencies } from '../../../interfaces/category'
import type { TutorEvaluationResults } from '../../../interfaces/evaluationResults'
import { PrintReport } from '../../components/PrintReport/PrintReport'

interface TutorEvaluationReportProps {
  tutor: { firstName: string; lastName: string }
  subtitle: string
  tutorTitle: string
  categories: CategoryWithCompetencies[]
  results: TutorEvaluationResults
  className?: string
}

export const TutorEvaluationReport = ({
  tutor,
  subtitle,
  tutorTitle,
  categories,
  results,
  className,
}: TutorEvaluationReportProps) => {
  const scores = results.results.map((result) => ({
    id: result.competencyID,
    courseParticipationID: results.tutorID,
    coursePhaseID: results.coursePhaseID,
    competencyID: result.competencyID,
    scoreLevel: mapNumberToScoreLevel(result.averageScoreNumeric),
    averageScoreNumeric: result.averageScoreNumeric,
  }))

  return (
    <PrintReport
      className={className}
      title={`${tutorTitle} Evaluation Results for ${getStudentName(tutor)}`}
      subtitle={subtitle}
      meta={
        <>
          <span>
            <strong>Evaluators:</strong> {results.evaluatorCount}
          </span>
          <span>
            Anonymized: scores are averages of competencies rated by at least two students, and
            feedback is shown without authors once at least two students wrote some.
          </span>
        </>
      }
      categories={categories}
      scores={scores}
      feedbackItems={results.feedbackItems}
    />
  )
}
