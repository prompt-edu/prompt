import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useGetMailingIsConfigured } from '@tumaet/prompt-shared-state'
import {
  ErrorPage,
  ManagementPageHeader,
  MissingSettings,
  type MissingSettingsItem,
  QueryGate,
} from '@tumaet/prompt-ui-components'
import { CalendarClock, MailWarningIcon, Star, Users } from 'lucide-react'
import { type ElementType, useEffect, useMemo, useRef, useState } from 'react'
import { useParams } from 'react-router-dom'
import { useDebouncedCallback } from 'use-debounce'
import type {
  AttributeDef,
  Constraint,
  MatchingConfig,
  MatchingConfigInput,
} from '../../interfaces/matching'
import type { Skill } from '../../interfaces/skill'
import type { TeamWithSize } from '../../interfaces/team'
import type { SurveyTimeframe } from '../../interfaces/timeframe'
import { teamAllocationCache, teamAllocationKeys } from '../../network/cache'
import { updateMatchingConfig } from '../../network/mutations/updateMatchingConfig'
import { getAllSkills } from '../../network/queries/getAllSkills'
import { getAllTeams } from '../../network/queries/getAllTeams'
import { getConfig } from '../../network/queries/getConfig'
import { getConstraints } from '../../network/queries/getConstraints'
import { getMatchingAttributes } from '../../network/queries/getMatchingAttributes'
import { getMatchingConfig } from '../../network/queries/getMatchingConfig'
import { getMatchingWorkspace } from '../../network/queries/getMatchingWorkspace'
import { getSurveyTimeframe } from '../../network/queries/getSurveyTimeframe'
import { validateMatchingConfig, withValidHiddenFields } from '../../utils/configValidation'
import { createSaveQueue } from '../../utils/saveQueue'
import { serverErrorMessage } from '../../utils/serverError'
import { runStudentDataChecks } from '../../utils/studentDataChecks'
import { unusableConstraintCounts } from '../../utils/unusableConstraints'
import { CountryListsSection } from './components/CountryListsSection'
import { MailSettingsSection } from './components/MailSettingsSection'
import { MatchingSection } from './components/MatchingSection'
import { ProjectsSection } from './components/ProjectsSection'
import { AUTOSAVE_DELAY_MS, type SaveState, SaveStatus } from './components/SaveStatus'
import type { ConfigChange } from './components/SettingsLayout'
import { SurveySection } from './components/SurveySection'
import { useKeepEditedSettingInPlace } from './hooks/useKeepEditedSettingInPlace'

const MISSING_CONFIGS: Record<string, { title: string; icon: ElementType; description: string }> = {
  surveyTimeframe: {
    title: 'Survey Timeframe',
    icon: CalendarClock,
    description: 'Set when students can answer the survey, in Survey and Skills below.',
  },
  teams: {
    title: 'Teams',
    icon: Users,
    description: 'Add the teams students are matched to, in Projects below.',
  },
  skills: {
    title: 'Skills',
    icon: Star,
    description:
      'The survey asks for skills, but there are none yet. Add them in Survey and Skills below.',
  },
}

const toInput = ({ lotSeed: _lotSeed, updatedAt: _updatedAt, ...input }: MatchingConfig) => input

export const SettingsPage = () => {
  const { phaseId = '' } = useParams<{ phaseId: string }>()
  const queryClient = useQueryClient()
  const mailingConfigured = useGetMailingIsConfigured()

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
  const constraintsQuery = useQuery<Constraint[]>({
    queryKey: teamAllocationKeys.matching.constraints(phaseId),
    queryFn: () => getConstraints(phaseId),
  })
  const workspaceQuery = useQuery({
    queryKey: teamAllocationKeys.matching.workspace(phaseId),
    queryFn: () => getMatchingWorkspace(phaseId),
  })

  // The config as edited here. It stays the source of the form after a save, so a refetch never
  // resets a field the lecturer is typing in.
  const [draft, setDraft] = useState<MatchingConfigInput | null>(null)
  const [saveState, setSaveState] = useState<SaveState>({ kind: 'idle' })
  const saved = configQuery.data ? toInput(configQuery.data) : null
  const current = draft ?? saved

  // Editors that keep their first change handler read the latest values through these
  const latest = useRef<MatchingConfigInput | null>(null)
  const savedRef = useRef(saved)
  savedRef.current = saved

  const [pushSave] = useState(() =>
    createSaveQueue<MatchingConfigInput>(
      async (config) => {
        const result = await updateMatchingConfig(
          phaseId,
          withValidHiddenFields(config, savedRef.current ?? config),
        )
        queryClient.setQueryData(teamAllocationKeys.matching.config(phaseId), result)
        teamAllocationCache.matchingConfigChanged(queryClient, phaseId)
        if (latest.current === config) setSaveState({ kind: 'saved' })
      },
      (error) =>
        setSaveState({
          kind: 'failed',
          message: serverErrorMessage(error, 'Could not save the settings.'),
        }),
    ),
  )

  const saveLatest = useDebouncedCallback(() => {
    const config = latest.current
    if (!config) return
    const problem = validateMatchingConfig(config)
    if (problem) setSaveState({ kind: 'invalid', message: problem })
    else pushSave(config)
  }, AUTOSAVE_DELAY_MS)

  // Leaving the page saves the last change right away
  useEffect(() => () => void saveLatest.flush(), [saveLatest])

  const updateConfig: ConfigChange = (patch) => {
    const base = latest.current ?? savedRef.current
    if (!base) return
    const next = { ...base, ...(typeof patch === 'function' ? patch(base) : patch) }
    latest.current = next
    setDraft(next)
    setSaveState({ kind: 'saving' })
    saveLatest()
  }

  const missingRef = useRef<HTMLDivElement>(null)
  useKeepEditedSettingInPlace(missingRef)

  const checks = useMemo(() => {
    const workspace = workspaceQuery.data
    return workspace && workspace.students.length > 0
      ? runStudentDataChecks(
          workspace.students,
          workspace.config.levelSource,
          constraintsQuery.data ?? [],
        )
      : []
  }, [workspaceQuery.data, constraintsQuery.data])

  const missing: MissingSettingsItem[] = [
    ...(mailingConfigured
      ? []
      : [
          {
            title: 'Course Sender Information',
            icon: MailWarningIcon,
            description:
              'The course has no reply-to address yet, so no matching mail goes out. Set it in the course settings.',
          },
        ]),
    ...Object.entries(completenessQuery.data ?? {})
      .filter(([, isSet]) => !isSet)
      .map(([key]) => MISSING_CONFIGS[key] ?? { title: key, icon: Users }),
    ...checks
      .filter((check) => !check.isValid)
      .map((check) => ({
        title: `${check.label} from earlier phases`,
        icon: check.icon,
        description: [check.problemDescription, check.details].filter(Boolean).join(' '),
      })),
  ]

  if (!phaseId) return <ErrorPage description='Invalid course phase ID' />

  return (
    <div className='space-y-6 pb-24'>
      <ManagementPageHeader>Settings</ManagementPageHeader>
      <div ref={missingRef} className='empty:hidden'>
        <MissingSettings elements={missing} />
      </div>
      <QueryGate
        queries={[configQuery, attributesQuery, skillsQuery, teamsQuery, timeframeQuery]}
        errorFallback={({ refetch }) => (
          <ErrorPage onRetry={refetch} description='Could not fetch the settings' />
        )}
      >
        {() => {
          if (!current || !timeframeQuery.data) return null
          const unusable = unusableConstraintCounts(constraintsQuery.data ?? [], current)
          return (
            <>
              <ProjectsSection phaseId={phaseId} attributes={attributesQuery.data ?? []} />
              <CountryListsSection phaseId={phaseId} />
              <SurveySection
                config={current}
                onChange={updateConfig}
                timeframe={timeframeQuery.data}
                teamCount={teamsQuery.data?.length ?? 0}
                skills={skillsQuery.data ?? []}
                unusableSkillConstraints={unusable.skills}
              />
              <MatchingSection
                config={current}
                onChange={updateConfig}
                attributes={attributesQuery.data ?? []}
                unusableLevelConstraints={unusable.level}
              />
              <MailSettingsSection config={current} onChange={updateConfig} />
            </>
          )
        }}
      </QueryGate>
      <SaveStatus
        state={saveState}
        onRetry={() => {
          setSaveState({ kind: 'saving' })
          saveLatest()
          saveLatest.flush()
        }}
      />
    </div>
  )
}
