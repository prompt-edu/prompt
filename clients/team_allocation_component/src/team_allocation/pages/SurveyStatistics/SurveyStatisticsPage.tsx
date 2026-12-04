import { useQuery } from '@tanstack/react-query'
import { useGetCoursePhaseParticipants } from '@tumaet/prompt-shared-state'
import {
  Alert,
  AlertDescription,
  AlertTitle,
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
import { useParams } from 'react-router-dom'
import type { MatchingConfig } from '../../interfaces/matching'
import type { SurveyStatistics } from '../../interfaces/surveyStatistics'
import type { SurveyTimeframe } from '../../interfaces/timeframe'
import { teamAllocationKeys } from '../../network/cache'
import { getMatchingConfig } from '../../network/queries/getMatchingConfig'
import { getSurveyStatistics } from '../../network/queries/getSurveyStatistics'
import { getSurveyTimeframe } from '../../network/queries/getSurveyTimeframe'
import { SkillDistributionChart } from './components/SkillDistributionChart'
import { SurveySummaryCards } from './components/SurveySummaryCards'
import { TeamPopularityChart } from './components/TeamPopularityChart'

const StatisticsSkeleton = () => (
  <>
    <div className='grid gap-4 md:grid-cols-3'>
      <Skeleton className='h-[120px]' />
      <Skeleton className='h-[120px]' />
      <Skeleton className='h-[120px]' />
    </div>
    <Skeleton className='h-[420px]' />
    <Skeleton className='h-[420px]' />
  </>
)

export const SurveyStatisticsPage = () => {
  const { phaseId } = useParams<{ phaseId: string }>()

  const {
    data: statistics,
    isPending,
    isError,
  } = useQuery<SurveyStatistics>({
    queryKey: teamAllocationKeys.survey.statistics(phaseId),
    queryFn: () => getSurveyStatistics(phaseId ?? ''),
    enabled: !!phaseId,
  })

  const { data: participations } = useGetCoursePhaseParticipants()

  const { data: timeframe } = useQuery<SurveyTimeframe>({
    queryKey: teamAllocationKeys.survey.timeframe(phaseId),
    queryFn: () => getSurveyTimeframe(phaseId ?? ''),
    enabled: !!phaseId,
  })

  const configQuery = useQuery<MatchingConfig>({
    queryKey: teamAllocationKeys.matching.config(phaseId),
    queryFn: () => getMatchingConfig(phaseId ?? ''),
    enabled: !!phaseId,
  })
  const config = configQuery.data

  if (isError || configQuery.isError) {
    return <ErrorPage />
  }

  const surveyStillOpen =
    !!timeframe?.timeframeSet && dayjs(timeframe.surveyDeadline).isAfter(dayjs())

  const hasTeamData = (statistics?.teamPopularityStatistics ?? []).length > 0
  const hasSkillData = (statistics?.skillDistributionStatistics ?? []).length > 0
  const ranksTeams = config?.preferenceMode !== 'none'
  const teamCount = statistics?.teamPopularityStatistics.length ?? 0
  const maxRank = config?.preferenceMode === 'top_k' ? Math.min(config.topK, teamCount) : teamCount

  return (
    <div className='flex flex-col gap-6'>
      <ManagementPageHeader>Survey Statistics</ManagementPageHeader>

      {isPending || !config ? (
        <StatisticsSkeleton />
      ) : !config.surveyEnabled ? (
        <Alert>
          <BarChart3 className='h-4 w-4' />
          <AlertTitle>The survey is turned off</AlertTitle>
          <AlertDescription>
            Turn the survey on in the setup to collect team preferences and skills.
          </AlertDescription>
        </Alert>
      ) : (
        <>
          {surveyStillOpen && (
            <Alert>
              <Clock className='h-4 w-4' />
              <AlertTitle>Survey still open</AlertTitle>
              <AlertDescription>
                Students can respond until{' '}
                {dayjs(timeframe.surveyDeadline).format('MMM D, YYYY [at] h:mm A')}. These results
                are live and will change as more responses come in.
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
                  Number of students who ranked each team as one of their top choices. Taller bars
                  mean higher demand. Hover or tap a bar for the full rank breakdown.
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
    </div>
  )
}
