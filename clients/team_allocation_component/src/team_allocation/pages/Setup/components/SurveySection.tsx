import {
  Alert,
  AlertDescription,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Switch,
} from '@tumaet/prompt-ui-components'
import { AlertCircle, ClipboardList } from 'lucide-react'
import { NumberInput } from '../../../components/NumberInput'
import type { MatchingConfigInput, PreferenceMode } from '../../../interfaces/matching'
import type { SurveyTimeframe } from '../../../interfaces/timeframe'
import { type ConfigChange, SettingRow, SetupSection } from './SetupLayout'
import { SurveyLinkCard } from './SurveyLinkCard'
import { SurveyTimeframeSettings } from './SurveyTimeframeSettings'

const PREFERENCE_MODES: { value: PreferenceMode; label: string }[] = [
  { value: 'all', label: 'Rank every team' },
  { value: 'top_k', label: 'Rank the top teams' },
  { value: 'none', label: 'No ranking' },
]

interface SurveySectionProps {
  config: MatchingConfigInput
  onChange: ConfigChange
  timeframe: SurveyTimeframe
  teamCount: number
}

export const SurveySection = ({ config, onChange, timeframe, teamCount }: SurveySectionProps) => (
  <SetupSection
    icon={<ClipboardList className='h-5 w-5 text-primary' />}
    title='Survey'
    description='Optional. Without a survey, students see no form in this phase and the matching only uses data from earlier phases.'
  >
    <SettingRow
      id='survey-enabled'
      label='Ask students'
      description='Students rank teams and rate their skills before the matching.'
    >
      <Switch
        id='survey-enabled'
        checked={config.surveyEnabled}
        onCheckedChange={(surveyEnabled) => onChange({ surveyEnabled })}
      />
    </SettingRow>

    {config.surveyEnabled && (
      <>
        <SettingRow
          id='preference-mode'
          label='Team ranking'
          description='How many teams each student ranks.'
        >
          <Select
            value={config.preferenceMode}
            onValueChange={(value) => onChange({ preferenceMode: value as PreferenceMode })}
          >
            <SelectTrigger id='preference-mode' className='w-56'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {PREFERENCE_MODES.map((mode) => (
                <SelectItem key={mode.value} value={mode.value}>
                  {mode.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </SettingRow>

        {config.preferenceMode === 'top_k' && (
          <SettingRow
            id='top-k'
            label='Teams to rank'
            description={`Each student ranks exactly this many teams, or every team when the phase has fewer${teamCount > 0 ? ` (it has ${teamCount})` : ''}.`}
          >
            <NumberInput
              id='top-k'
              min={1}
              className='w-24'
              value={config.topK}
              onValueChange={(topK) => onChange({ topK: topK ?? Number.NaN })}
            />
          </SettingRow>
        )}

        <SettingRow
          id='skills-enabled'
          label='Skill self-assessment'
          description='Students rate themselves in the skills you set up below.'
        >
          <Switch
            id='skills-enabled'
            checked={config.skillsEnabled}
            onCheckedChange={(skillsEnabled) => onChange({ skillsEnabled })}
          />
        </SettingRow>

        {config.preferenceMode === 'none' && !config.skillsEnabled && (
          <Alert>
            <AlertCircle className='h-4 w-4' />
            <AlertDescription>
              Without a ranking and without skills the survey asks nothing. Turn the survey off
              instead.
            </AlertDescription>
          </Alert>
        )}

        <SurveyTimeframeSettings surveyTimeframe={timeframe} />
        <SurveyLinkCard />
      </>
    )}
  </SetupSection>
)
