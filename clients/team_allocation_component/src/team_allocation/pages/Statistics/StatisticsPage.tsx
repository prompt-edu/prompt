import { useQuery } from '@tanstack/react-query'
import { useGetCoursePhaseParticipants } from '@tumaet/prompt-shared-state'
import {
  Alert,
  AlertDescription,
  AlertTitle,
  Badge,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  ErrorPage,
  ManagementPageHeader,
  Skeleton,
} from '@tumaet/prompt-ui-components'
import dayjs from 'dayjs'
import { BarChart3, Clock, Star } from 'lucide-react'
import { useMemo } from 'react'
import { useParams } from 'react-router-dom'
import type { Workspace } from '../../interfaces/matching'
import type { SurveyStatistics } from '../../interfaces/surveyStatistics'
import type { SurveyTimeframe } from '../../interfaces/timeframe'
import { teamAllocationKeys } from '../../network/cache'
import { getMatchingWorkspace } from '../../network/queries/getMatchingWorkspace'
import { getSurveyStatistics } from '../../network/queries/getSurveyStatistics'
import { getSurveyTimeframe } from '../../network/queries/getSurveyTimeframe'
import { TONE_CLASS, workspaceState } from '../Matching/utils/status'
import { MatchingSummaryCards } from './components/MatchingSummaryCards'
import { SkillDistributionChart } from './components/SkillDistributionChart'
import { SurveySummaryCards } from './components/SurveySummaryCards'
import { TeamCompositionCard } from './components/TeamCompositionCard'
import { TeamPopularityChart } from './components/TeamPopularityChart'
import { matchingOverview } from './utils/matchingOverview'

const StatisticsSkeleton = ({ cards }: { cards: number }) => (
  <>
    <div
      className={
        cards === 4 ? 'grid gap-4 md:grid-cols-2 xl:grid-cols-4' : 'grid gap-4 md:grid-cols-3'
      }
    >
      {Array.from({ length: cards }, (_, i) => (
        <Skeleton key={i} className='h-[120px]' />
      ))}
    </div>
    <Skeleton className='h-[420px]' />
  </>
)

export const StatisticsPage = () => {
  const { phaseId } = useParams<{ phaseId: string }>()

  const workspaceQuery = useQuery<Workspace>({
    queryKey: teamAllocationKeys.matching.workspace(phaseId),
    queryFn: () => getMatchingWorkspace(phaseId ?? ''),
    enabled: !!phaseId,
  })
  const workspace = workspaceQuery.data
  const config = workspace?.config
  const surveyEnabled = config?.surveyEnabled ?? false
  const overview = useMemo(() => workspace && matchingOverview(workspace), [workspace])

  const {
    data: statistics,
    isPending,
    isError,
  } = useQuery<SurveyStatistics>({
    queryKey: teamAllocationKeys.survey.statistics(phaseId),
    queryFn: () => getSurveyStatistics(phaseId ?? ''),
    enabled: !!phaseId && surveyEnabled,
  })

  const { data: participations } = useGetCoursePhaseParticipants()

  const { data: timeframe } = useQuery<SurveyTimeframe>({
    queryKey: teamAllocationKeys.survey.timeframe(phaseId),
    queryFn: () => getSurveyTimeframe(phaseId ?? ''),
    enabled: !!phaseId && surveyEnabled,
  })

  if (workspaceQuery.isError) {
    return <ErrorPage onRetry={() => workspaceQuery.refetch()} />
  }

  if (!workspace || !config || !overview) {
    return (
      <div className='flex flex-col gap-6'>
        <ManagementPageHeader>Statistics</ManagementPageHeader>
        <StatisticsSkeleton cards={4} />
      </div>
    )
  }

  const state = workspaceState(workspace)
  const surveyStillOpen =
    !!timeframe?.timeframeSet && dayjs(timeframe.surveyDeadline).isAfter(dayjs())

  const hasTeamData = (statistics?.teamPopularityStatistics ?? []).length > 0
  const hasSkillData = (statistics?.skillDistributionStatistics ?? []).length > 0
  const ranksTeams = config.preferenceMode !== 'none'
  const teamCount = statistics?.teamPopularityStatistics.length ?? 0
  const maxRank = config.preferenceMode === 'top_k' ? Math.min(config.topK, teamCount) : teamCount

  return (
    <div className='flex flex-col gap-6'>
      <ManagementPageHeader>Statistics</ManagementPageHeader>

      <div className='flex flex-col gap-1'>
        <div className='flex flex-wrap items-center gap-2'>
          <h2 className='text-xl font-semibold'>Current Matching</h2>
          <Badge variant='outline' className={TONE_CLASS[state.tone]} title={state.title}>
            {state.label}
          </Badge>
        </div>
        <p className='text-sm text-muted-foreground'>
          These numbers follow the draft on the Matching page. {state.title}
        </p>
      </div>

      <MatchingSummaryCards
        overview={overview}
        showWaitlist={config.waitlistAllowed || overview.summary.waitlisted > 0}
      />

      <TeamCompositionCard workspace={workspace} teams={overview.teams} />

      {!surveyEnabled ? (
        <p className='text-sm text-muted-foreground'>
          Survey statistics appear here when the survey is turned on in the settings.
        </p>
      ) : (
        <>
          <h2 className='text-xl font-semibold'>Survey</h2>

          {isError ? (
            <Alert variant='destructive'>
              <AlertTitle>Could not load the survey statistics</AlertTitle>
              <AlertDescription>Reload the page to try again.</AlertDescription>
            </Alert>
          ) : isPending ? (
            <StatisticsSkeleton cards={3} />
          ) : (
            <>
              {surveyStillOpen && (
                <Alert>
                  <Clock className='h-4 w-4' />
                  <AlertTitle>Survey still open</AlertTitle>
                  <AlertDescription>
                    Students can respond until{' '}
                    {dayjs(timeframe.surveyDeadline).format('MMM D, YYYY [at] h:mm A')}. These
                    results are live and will change as more responses come in.
                  </AlertDescription>
                </Alert>
              )}

              <SurveySummaryCards
                statistics={statistics}
                participantCount={participations?.participations?.length}
                showPopularity={ranksTeams}
              />

              {ranksTeams && (
                <Card>
                  <CardHeader>
                    <CardTitle className='flex items-center gap-2'>
                      <Star className='h-5 w-5' />
                      Team Popularity
                    </CardTitle>
                    <CardDescription>
                      Number of students who ranked each team as one of their top choices. Taller
                      bars mean higher demand. Hover or tap a bar for the full rank breakdown.
                    </CardDescription>
                  </CardHeader>
                  <CardContent>
                    {hasTeamData ? (
                      <TeamPopularityChart
                        data={statistics.teamPopularityStatistics}
                        maxRank={maxRank}
                      />
                    ) : (
                      <div className='h-[300px] flex items-center justify-center text-muted-foreground'>
                        No team preference data available yet.
                      </div>
                    )}
                  </CardContent>
                </Card>
              )}

              {config.skillsEnabled && (
                <Card>
                  <CardHeader>
                    <CardTitle className='flex items-center gap-2'>
                      <BarChart3 className='h-5 w-5' />
                      Skill Distribution
                    </CardTitle>
                    <CardDescription>
                      Self-reported proficiency levels across all survey respondents per skill
                    </CardDescription>
                  </CardHeader>
                  <CardContent>
                    {hasSkillData ? (
                      <SkillDistributionChart data={statistics.skillDistributionStatistics} />
                    ) : (
                      <div className='h-[300px] flex items-center justify-center text-muted-foreground'>
                        No skill data available yet.
                      </div>
                    )}
                  </CardContent>
                </Card>
              )}
            </>
          )}
        </>
      )}
    </div>
  )
}
