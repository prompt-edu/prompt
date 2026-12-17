import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, AlertDescription, AlertTitle, Button } from '@tumaet/prompt-ui-components'
import dayjs from 'dayjs'
import { AlertTriangle, CheckCircle, CheckCircle2, Loader2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useParams } from 'react-router-dom'
import type { SurveyForm } from '../../../interfaces/surveyForm'
import type { SurveyResponse } from '../../../interfaces/surveyResponse'
import { teamAllocationCache } from '../../../network/cache'
import { postSurveyResponse } from '../../../network/mutations/postSurveyResponse'
import {
  buildSurveyResponse,
  hasSubmittedSurvey,
  initialRanking,
  isSurveyComplete,
  rankedTeamCount,
  type SkillRatings,
  savedRankingFits,
} from '../../../utils/surveyRules'
import { SkillRanking } from './SkillRanking'
import { SurveyStatusBar } from './SurveyStatusBar'
import { TeamRanking } from './TeamRanking'

interface SurveyFormProps {
  surveyForm: SurveyForm
  surveyResponse: SurveyResponse | undefined
  isStudent: boolean
}

export const SurveyFormComponent = ({ surveyForm, surveyResponse, isStudent }: SurveyFormProps) => {
  const { phaseId } = useParams<{ phaseId: string }>()
  const queryClient = useQueryClient()

  // Local state for ranking teams and rating skills
  const [teamRanking, setTeamRanking] = useState<string[]>([])
  const [skillRatings, setSkillRatings] = useState<SkillRatings>({})
  const [submitError, setSubmitError] = useState<string | null>(null)
  const [submitSuccess, setSubmitSuccess] = useState<boolean>(false)
  // Whether the student moved a team since the form loaded
  const [rankingTouched, setRankingTouched] = useState(false)

  // Store the original data for comparison
  const [initialTeamRanking, setInitialTeamRanking] = useState<string[]>([])
  const [initialSkillRatings, setInitialSkillRatings] = useState<SkillRatings>({})

  const rankedCount = rankedTeamCount(
    surveyForm.preferenceMode,
    surveyForm.topK,
    surveyForm.teams.length,
  )
  const asksSkills = surveyForm.skillsEnabled && surveyForm.skills.length > 0
  const savedFits = savedRankingFits(surveyForm, surveyResponse)
  const rankingChosen = rankingTouched || savedFits
  // The student ranked before, but the teams or the number to rank changed since
  const needsNewRanking =
    rankedCount > 0 && (surveyResponse?.teamPreferences?.length ?? 0) > 0 && !savedFits

  // When form and response are loaded, initialize the local state.
  useEffect(() => {
    if (!surveyForm) return

    // Teams start in a random order to avoid bias
    const shuffled = surveyForm.teams.map((team) => team.id).sort(() => Math.random() - 0.5)
    const newTeamRanking = initialRanking(surveyForm, surveyResponse, shuffled)
    setTeamRanking(newTeamRanking)
    setInitialTeamRanking(newTeamRanking)
    setRankingTouched(false)

    const currentSkillIDs = new Set(surveyForm.skills.map((s) => s.id))
    const newSkillRatings: SkillRatings = {}
    surveyResponse?.skillResponses?.forEach((sr) => {
      if (currentSkillIDs.has(sr.skillID)) {
        newSkillRatings[sr.skillID] = sr.skillLevel
      }
    })

    setSkillRatings(newSkillRatings)
    setInitialSkillRatings(newSkillRatings)
  }, [surveyForm, surveyResponse])

  // Mutation for submitting the updated survey response.
  const updateSurveyResponseMutation = useMutation({
    mutationFn: (response: SurveyResponse) => postSurveyResponse(phaseId ?? '', response),
    onSuccess: () => {
      teamAllocationCache.mySurveyResponseSubmitted(queryClient, phaseId)
      setSubmitError(null)
      setSubmitSuccess(true)
      // Reset the initial state to match the newly submitted data
      setInitialTeamRanking(teamRanking)
      setInitialSkillRatings(skillRatings)
    },
    onError: () => {
      setSubmitError('Failed to update your survey response. Please try again.')
      setSubmitSuccess(false)
    },
  })

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    updateSurveyResponseMutation.mutate(buildSurveyResponse(surveyForm, teamRanking, skillRatings))
  }

  // Compute status for the top of the page
  let status: 'Not submitted' | 'Submitted' | 'Modified' = 'Not submitted'
  if (hasSubmittedSurvey(surveyForm, surveyResponse)) {
    const sameTeamRanking =
      JSON.stringify(teamRanking.slice(0, rankedCount)) ===
      JSON.stringify(initialTeamRanking.slice(0, rankedCount))
    const sameSkillRatings = JSON.stringify(skillRatings) === JSON.stringify(initialSkillRatings)
    status = sameTeamRanking && sameSkillRatings ? 'Submitted' : 'Modified'
  }

  const now = dayjs()
  const deadlineTime = dayjs(surveyForm.deadline)
  const diff = deadlineTime.diff(now, 'second')
  const hasDeadlinePassed = diff <= 0

  return (
    <div className='space-y-8'>
      {submitSuccess ? (
        <div className='text-center space-y-4'>
          <div className='flex flex-col items-center space-y-2 text-green-500'>
            <CheckCircle className='h-12 w-12' />
            <h2 className='text-2xl font-semibold'>Success</h2>
          </div>
          <p className='text-muted-foreground max-w-md mx-auto'>
            You have successfully submitted the Survey. You can re-submit the survey until the{' '}
            {dayjs(surveyForm.deadline).format('MMM D, YYYY [at] h:mm A')}, if you want to change
            your answers.
          </p>
          <div className='pt-4'>
            <Button onClick={() => setSubmitSuccess(false)}>Go back to survey</Button>
          </div>
        </div>
      ) : (
        <>
          <SurveyStatusBar deadline={surveyForm.deadline} status={status} />

          <form onSubmit={handleSubmit} className='space-y-8'>
            {needsNewRanking && (
              <Alert>
                <AlertTriangle className='h-4 w-4' />
                <AlertTitle>Please rank the teams again</AlertTitle>
                <AlertDescription>
                  The teams or the number of teams to rank changed after you submitted. Your earlier
                  ranking no longer counts, so order the teams and submit again.
                </AlertDescription>
              </Alert>
            )}

            {rankedCount > 0 && (
              <TeamRanking
                teamRanking={teamRanking}
                teams={surveyForm.teams}
                rankedCount={rankedCount}
                setTeamRanking={(ranking) => {
                  setTeamRanking(ranking)
                  setRankingTouched(true)
                }}
                disabled={!isStudent || updateSurveyResponseMutation.isPending || hasDeadlinePassed}
              />
            )}

            {asksSkills && (
              <SkillRanking
                skills={surveyForm.skills}
                skillRatings={skillRatings}
                setSkillRatings={setSkillRatings}
                disabled={!isStudent || updateSurveyResponseMutation.isPending || hasDeadlinePassed}
              />
            )}

            {submitError && (
              <Alert variant='destructive' className='mb-4 w-full'>
                <AlertTriangle className='h-4 w-4' />
                <AlertTitle>Error</AlertTitle>
                <AlertDescription>{submitError}</AlertDescription>
              </Alert>
            )}

            {submitSuccess && (
              <div className='flex items-center gap-2 text-green-600'>
                <CheckCircle2 className='h-5 w-5' />
                <span>Survey response submitted successfully!</span>
              </div>
            )}

            {rankedCount > 0 && !rankingChosen && (
              <p className='text-sm text-muted-foreground'>
                The teams start in a random order. Move at least one team to set your own order
                before you submit.
              </p>
            )}

            <Button
              type='submit'
              size='lg'
              disabled={
                !isStudent ||
                updateSurveyResponseMutation.isPending ||
                !isSurveyComplete(surveyForm, teamRanking, skillRatings, rankingChosen) ||
                hasDeadlinePassed
              }
              className='w-full sm:w-auto'
            >
              {updateSurveyResponseMutation.isPending ? (
                <>
                  <Loader2 className='mr-2 h-4 w-4 animate-spin' />
                  Submitting...
                </>
              ) : (
                'Submit Survey Response'
              )}
            </Button>
          </form>
        </>
      )}
    </div>
  )
}
