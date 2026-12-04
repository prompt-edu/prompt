import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ErrorPage,
  ManagementPageHeader,
  MissingSettings,
  type MissingSettingsItem,
  QueryGate,
  SaveChangesAlert,
} from '@tumaet/prompt-ui-components'
import { Loader2 } from 'lucide-react'
import { useState } from 'react'
import { useParams } from 'react-router-dom'
import type { AttributeDef, MatchingConfig, MatchingConfigInput } from '../../interfaces/matching'
import type { Skill } from '../../interfaces/skill'
import type { TeamWithSize } from '../../interfaces/team'
import type { SurveyTimeframe } from '../../interfaces/timeframe'
import { teamAllocationCache, teamAllocationKeys } from '../../network/cache'
import { updateMatchingConfig } from '../../network/mutations/updateMatchingConfig'
import { getAllSkills } from '../../network/queries/getAllSkills'
import { getAllTeams } from '../../network/queries/getAllTeams'
import { getConfig } from '../../network/queries/getConfig'
import { getMatchingAttributes } from '../../network/queries/getMatchingAttributes'
import { getMatchingConfig } from '../../network/queries/getMatchingConfig'
import { getSurveyTimeframe } from '../../network/queries/getSurveyTimeframe'
import { validateMatchingConfig, withValidHiddenFields } from '../../utils/configValidation'
import { serverErrorMessage } from '../../utils/serverError'
import { MailTemplatesSection } from './components/MailTemplatesSection'
import { MatchingSection } from './components/MatchingSection'
import { PreviousPhaseDataCheck } from './components/PreviousPhaseData/PreviousPhaseDataCheck'
import { ProjectsSection } from './components/ProjectsSection'
import type { ConfigChange } from './components/SetupLayout'
import { SkillSettings } from './components/SkillSettings'
import { SurveySection } from './components/SurveySection'

const MISSING_CONFIG_TITLES: Record<string, string> = {
  surveyTimeframe: 'Survey Timeframe',
  teams: 'Teams',
  skills: 'Skills',
}

const toInput = ({ lotSeed: _lotSeed, updatedAt: _updatedAt, ...input }: MatchingConfig) => input

export const SetupPage = () => {
  const { phaseId = '' } = useParams<{ phaseId: string }>()
  const queryClient = useQueryClient()

  const configQuery = useQuery<MatchingConfig>({
    queryKey: teamAllocationKeys.matching.config(phaseId),
    queryFn: () => getMatchingConfig(phaseId),
  })
  const attributesQuery = useQuery<AttributeDef[]>({
    queryKey: teamAllocationKeys.matching.attributes(phaseId),
    queryFn: () => getMatchingAttributes(phaseId),
  })
  const skillsQuery = useQuery<Skill[]>({
    queryKey: teamAllocationKeys.skills(phaseId),
    queryFn: () => getAllSkills(phaseId),
  })
  const teamsQuery = useQuery<TeamWithSize[]>({
    queryKey: teamAllocationKeys.teams(phaseId),
    queryFn: () => getAllTeams(phaseId),
  })
  const timeframeQuery = useQuery<SurveyTimeframe>({
    queryKey: teamAllocationKeys.survey.timeframe(phaseId),
    queryFn: () => getSurveyTimeframe(phaseId),
  })
  const completenessQuery = useQuery<Record<string, boolean>>({
    queryKey: teamAllocationKeys.config(phaseId),
    queryFn: () => getConfig(phaseId),
  })

  // Unsaved edits of the config; null while it equals the saved one
  const [draft, setDraft] = useState<MatchingConfigInput | null>(null)
  // Remounts the mail editors on revert, as they only read their content once
  const [mailRevision, setMailRevision] = useState(0)

  const timeframe = timeframeQuery.data
  const saved = configQuery.data ? toInput(configQuery.data) : null
  const current = draft ?? saved
  const isModified = draft !== null && JSON.stringify(draft) !== JSON.stringify(saved)

  const updateConfig: ConfigChange = (patch) =>
    setDraft((previous) => {
      const base = previous ?? saved
      if (!base) return previous
      return { ...base, ...(typeof patch === 'function' ? patch(base) : patch) }
    })

  const saveConfig = async () => {
    if (!draft || !saved) return
    const problem = validateMatchingConfig(draft)
    if (problem) throw new Error(problem)
    try {
      const savedConfig = await updateMatchingConfig(phaseId, withValidHiddenFields(draft, saved))
      // Shown right away, so the form does not flash the old values until the refetch
      queryClient.setQueryData(teamAllocationKeys.matching.config(phaseId), savedConfig)
    } catch (error) {
      throw new Error(serverErrorMessage(error, 'Could not save the setup. Please try again.'))
    }
    teamAllocationCache.matchingConfigChanged(queryClient, phaseId)
    setDraft(null)
  }

  const missingConfigs: MissingSettingsItem[] = Object.entries(completenessQuery.data ?? {})
    .filter(([, isSet]) => !isSet)
    .map(([key]) => ({
      title: MISSING_CONFIG_TITLES[key] ?? key,
      icon: Loader2,
      description: `The ${(MISSING_CONFIG_TITLES[key] ?? key).toLowerCase()} configuration is missing.`,
    }))

  if (!phaseId) return <ErrorPage description='Invalid course phase ID' />

  return (
    <div className='space-y-6 pb-24'>
      <ManagementPageHeader>Setup</ManagementPageHeader>
      <MissingSettings elements={missingConfigs} />
      <QueryGate
        queries={[configQuery, attributesQuery, skillsQuery, teamsQuery, timeframeQuery]}
        errorFallback={({ refetch }) => (
          <ErrorPage onRetry={refetch} description='Could not fetch the setup' />
        )}
      >
        {() =>
          current &&
          timeframe && (
            <>
              <SurveySection
                config={current}
                onChange={updateConfig}
                timeframe={timeframe}
                teamCount={teamsQuery.data?.length ?? 0}
              />
              <MatchingSection
                config={current}
                onChange={updateConfig}
                attributes={attributesQuery.data ?? []}
              />
              <ProjectsSection phaseId={phaseId} attributes={attributesQuery.data ?? []} />
              {current.surveyEnabled && current.skillsEnabled && (
                <SkillSettings skills={skillsQuery.data ?? []} />
              )}
              <MailTemplatesSection key={mailRevision} config={current} onChange={updateConfig} />
              {isModified && (
                <SaveChangesAlert
                  message='You have unsaved changes to the setup'
                  saveChanges={saveConfig}
                  handleRevert={() => {
                    setDraft(null)
                    setMailRevision((revision) => revision + 1)
                  }}
                />
              )}
            </>
          )
        }
      </QueryGate>
      <PreviousPhaseDataCheck />
    </div>
  )
}
