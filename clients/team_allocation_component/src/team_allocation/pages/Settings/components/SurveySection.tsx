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
import type { Skill } from '../../../interfaces/skill'
import type { SurveyTimeframe } from '../../../interfaces/timeframe'
import {
  type ConfigChange,
  SettingRow,
  SettingsSection,
  UnusableConstraints,
} from './SettingsLayout'
import { SkillSettings } from './SkillSettings'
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
  skills: Skill[]
  unusableSkillConstraints: number
}

export const SurveySection = ({
  config,
  onChange,
  timeframe,
  teamCount,
  skills,
  unusableSkillConstraints,
}: SurveySectionProps) => {
  const skillWarning = (
    <UnusableConstraints
      count={unusableSkillConstraints}
      need='a skill level'
      fix='turn on the survey with the skill self-assessment'
    />
  )
  return (
    <SettingsSection
      icon={<ClipboardList className='h-5 w-5 text-primary' />}
      title='Survey and Skills'
      description='Before the matching, students can rank the teams and rate their skills. The survey is optional: without it, students see no form in this phase and the matching only uses data from earlier phases.'
    >
      <SettingRow
        id='survey-enabled'
        label='Ask students'
        description='Turns the survey on. Team rankings and skills exist only in the survey.'
      >
        <Switch
          id='survey-enabled'
          checked={config.surveyEnabled}
          onCheckedChange={(surveyEnabled) => onChange({ surveyEnabled })}
        />
      </SettingRow>

      {!config.surveyEnabled && skillWarning}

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
            description='Students rate themselves in the skills below.'
          >
            <Switch
              id='skills-enabled'
              checked={config.skillsEnabled}
              onCheckedChange={(skillsEnabled) => onChange({ skillsEnabled })}
            />
          </SettingRow>

          {config.skillsEnabled ? <SkillSettings skills={skills} /> : skillWarning}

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
    </SettingsSection>
  )
}
