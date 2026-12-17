import { useQuery } from '@tanstack/react-query'
import { useCourseStore } from '@tumaet/prompt-shared-state'
import {
  Alert,
  AlertDescription,
  AlertTitle,
  Card,
  CardDescription,
  CardHeader,
  CardTitle,
  ErrorPage,
  QueryGate,
} from '@tumaet/prompt-ui-components'
import { AlertCircle, AlertTriangle, CheckCircle2, Loader2 } from 'lucide-react'
import { useParams } from 'react-router-dom'
import type { MyPlacement } from '../../interfaces/matching'
import type { SurveyForm } from '../../interfaces/surveyForm'
import type { SurveyResponse } from '../../interfaces/surveyResponse'
import { teamAllocationKeys } from '../../network/cache'
import { getMyPlacement } from '../../network/queries/getMyPlacement'
import { getSurveyForm } from '../../network/queries/getSurveyForm'
import { getSurveyOwnResponse } from '../../network/queries/getSurveyOwnResponse'
import { hasSurveyQuestions } from '../../utils/surveyRules'
import { PlacementCard } from './components/PlacementCard'
import { SurveyFormComponent } from './components/SurveyForm'

const NoticeCard = ({
  icon,
  title,
  description,
}: {
  icon: React.ReactNode
  title: string
  description: string
}) => (
  <Card>
    <CardHeader className='space-y-1.5 pb-5 pt-6'>
      <div className='flex items-center gap-2.5'>
        {icon}
        <CardTitle className='text-lg font-semibold ml-2'>{title}</CardTitle>
      </div>
      <CardDescription className='text-sm text-muted-foreground/90 mt-1 ml-9'>
        {description}
      </CardDescription>
    </CardHeader>
  </Card>
)

const NothingToDo = () => (
  <NoticeCard
    icon={<CheckCircle2 className='h-4 w-4 text-green-600' aria-hidden='true' />}
    title='Nothing to do for now'
    description='Your instructors form the teams. You will see your team here once it is published.'
  />
)

export const StudentSurveyPage = () => {
  const { isStudentOfCourse } = useCourseStore()
  const { courseId, phaseId } = useParams<{ courseId: string; phaseId: string }>()
  const isStudent = isStudentOfCourse(courseId ?? '')

  const placementQuery = useQuery<MyPlacement>({
    queryKey: teamAllocationKeys.matching.myPlacement(phaseId),
    queryFn: () => getMyPlacement(phaseId ?? ''),
  })

  // Get the survey form (teams & skills); null while it is closed or turned off
  const surveyFormQuery = useQuery<SurveyForm | null>({
    queryKey: teamAllocationKeys.survey.form(phaseId),
    queryFn: () => getSurveyForm(phaseId ?? ''),
  })

  // Get the student's saved response, if any
  const studentSurveyResponseQuery = useQuery<SurveyResponse>({
    queryKey: teamAllocationKeys.survey.myResponse(phaseId),
    queryFn: () => getSurveyOwnResponse(phaseId ?? ''),
    enabled: isStudent,
  })

  return (
    <QueryGate
      queries={[placementQuery, surveyFormQuery, studentSurveyResponseQuery]}
      loadingFallback={
        <div className='container mx-auto px-4 py-16 flex flex-col items-center justify-center'>
          <Loader2 className='h-12 w-12 animate-spin text-primary mb-4' />
          <p className='text-muted-foreground animate-pulse'>Loading team allocation...</p>
        </div>
      }
      errorFallback={({ refetch }) => (
        <ErrorPage onRetry={refetch} description='Could not fetch the team allocation' />
      )}
    >
      {() => {
        const placement = placementQuery.data
        const surveyForm = surveyFormQuery.data ?? null
        if (!placement) return null
        // The survey only matters until the teams are published
        const showSurvey = placement.surveyEnabled && !placement.published

        return (
          <div className='px-4 py-8 space-y-8'>
            <div>
              <h1 className='text-4xl font-bold'>Team Allocation</h1>
              <p className='text-muted-foreground'>
                {showSurvey
                  ? 'Complete this survey to help us assign you to the most suitable team.'
                  : 'Your team for this course phase.'}
              </p>
            </div>

            {placement.published && <PlacementCard placement={placement} />}

            {showSurvey && !isStudent && (
              <Alert variant='destructive'>
                <AlertTriangle className='h-4 w-4' />
                <AlertTitle>Access Restricted</AlertTitle>
                <AlertDescription>
                  The survey is disabled because you are not a student of this course.
                </AlertDescription>
              </Alert>
            )}

            {showSurvey && !surveyForm && (
              <NoticeCard
                icon={<AlertCircle className='h-4 w-4 text-red-600' aria-hidden='true' />}
                title='Survey Not Available'
                description="This survey hasn't started yet. Please check back later."
              />
            )}

            {showSurvey && surveyForm && !hasSurveyQuestions(surveyForm) && <NothingToDo />}

            {showSurvey && surveyForm && hasSurveyQuestions(surveyForm) && (
              <SurveyFormComponent
                surveyForm={surveyForm}
                surveyResponse={studentSurveyResponseQuery.data}
                isStudent={isStudent}
              />
            )}

            {!placement.surveyEnabled && !placement.published && <NothingToDo />}
          </div>
        )
      }}
    </QueryGate>
  )
}
