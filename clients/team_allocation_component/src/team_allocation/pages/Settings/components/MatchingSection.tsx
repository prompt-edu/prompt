import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Switch,
} from '@tumaet/prompt-ui-components'
import { SlidersHorizontal } from 'lucide-react'
import { NumberInput } from '../../../components/NumberInput'
import type {
  AttributeDef,
  LevelSource,
  MatchingConfigInput,
  SeatPriority,
} from '../../../interfaces/matching'
import { TEAM_SIZE_KEY, unknownAttributeLabel } from '../../../utils/constraintFormat'
import {
  type ConfigChange,
  SettingRow,
  SettingsSection,
  UnusableConstraints,
} from './SettingsLayout'

const LEVEL_SOURCES: { value: LevelSource; label: string }[] = [
  { value: 'assessment', label: 'Assessment of an earlier phase' },
  { value: 'application', label: 'Application score' },
  { value: 'none', label: 'None' },
]

const SEAT_PRIORITIES: { value: SeatPriority; label: string }[] = [
  { value: 'level', label: 'By level' },
  { value: 'lot', label: 'By lot' },
]

const NO_ATTRIBUTE = 'none'

interface MatchingSectionProps {
  config: MatchingConfigInput
  onChange: ConfigChange
  attributes: AttributeDef[]
  unusableLevelConstraints: number
}

export const MatchingSection = ({
  config,
  onChange,
  attributes,
  unusableLevelConstraints,
}: MatchingSectionProps) => {
  const usesPreferences = config.surveyEnabled && config.preferenceMode !== 'none'
  const cardOptions = attributes.filter((attribute) => attribute.key !== TEAM_SIZE_KEY)

  const setCardAttribute = (index: number, key: string) => {
    const keys = [
      config.cardAttributes[0] ?? NO_ATTRIBUTE,
      config.cardAttributes[1] ?? NO_ATTRIBUTE,
    ]
    keys[index] = key
    onChange({ cardAttributes: keys.filter((k) => k !== NO_ATTRIBUTE) })
  }

  return (
    <SettingsSection
      icon={<SlidersHorizontal className='h-5 w-5 text-primary' />}
      title='Matching'
      description='How the matching run weighs preferences and constraints, and who gets a seat when there are not enough. Hard constraints and locked students always hold.'
    >
      {usesPreferences && (
        <SettingRow
          id='preference-weight'
          label='Weight of student preferences'
          description='0 to 100. Higher values give more students one of their first choices.'
        >
          <NumberInput
            id='preference-weight'
            min={0}
            max={100}
            className='w-24'
            value={config.preferenceWeight}
            onValueChange={(value) => onChange({ preferenceWeight: value ?? Number.NaN })}
          />
        </SettingRow>
      )}

      <SettingRow
        id='constraint-weight'
        label='Weight of soft constraints'
        description='0 to 100. Higher values fill the needs of the teams before the wishes of the students.'
      >
        <NumberInput
          id='constraint-weight'
          min={0}
          max={100}
          className='w-24'
          value={config.constraintWeight}
          onValueChange={(value) => onChange({ constraintWeight: value ?? Number.NaN })}
        />
      </SettingRow>

      <SettingRow
        id='waitlist-allowed'
        label='Allow a waitlist'
        description='Off: every student must get a team, and the run reports missing seats. On: students without a seat go to an ordered waitlist.'
      >
        <Switch
          id='waitlist-allowed'
          checked={config.waitlistAllowed}
          onCheckedChange={(waitlistAllowed) => onChange({ waitlistAllowed })}
        />
      </SettingRow>

      {config.waitlistAllowed && (
        <>
          <SettingRow
            id='seat-priority'
            label='Who gets a seat first'
            description={
              config.levelSource === 'none'
                ? 'Also sets the waitlist order. Without a level source, by level works like by lot.'
                : 'Also sets the waitlist order. By level breaks ties by lot. The lot uses a fixed seed for this phase, so a new run does not reshuffle.'
            }
          >
            <Select
              value={config.seatPriority}
              onValueChange={(value) => onChange({ seatPriority: value as SeatPriority })}
            >
              <SelectTrigger id='seat-priority' className='w-56'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {SEAT_PRIORITIES.map((priority) => (
                  <SelectItem key={priority.value} value={priority.value}>
                    {priority.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </SettingRow>

          <SettingRow
            id='show-waitlist-position'
            label='Students see their waitlist position'
            description='Shown as "3 of 12" after publishing. Turn it off to keep the order internal.'
          >
            <Switch
              id='show-waitlist-position'
              checked={config.showWaitlistPosition}
              onCheckedChange={(showWaitlistPosition) => onChange({ showWaitlistPosition })}
            />
          </SettingRow>
        </>
      )}

      <SettingRow
        id='level-source'
        label='Level source'
        description='The five score levels from an earlier phase, shown on each student and used for constraints and the waitlist order.'
      >
        <Select
          value={config.levelSource}
          onValueChange={(value) => onChange({ levelSource: value as LevelSource })}
        >
          <SelectTrigger id='level-source' className='w-56'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {LEVEL_SOURCES.map((source) => (
              <SelectItem key={source.value} value={source.value}>
                {source.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </SettingRow>
      <UnusableConstraints
        count={unusableLevelConstraints}
        need='a level'
        fix='choose a level source'
      />

      <SettingRow
        id='card-attribute-0'
        label='Student card shows'
        description='Two attributes in the second line of every student card on the matching page.'
      >
        <div className='flex flex-wrap gap-2'>
          {[0, 1].map((index) => {
            const value = config.cardAttributes[index] ?? NO_ATTRIBUTE
            const isUnknown =
              value !== NO_ATTRIBUTE && !cardOptions.some((attribute) => attribute.key === value)
            return (
              <Select
                key={index}
                value={value}
                onValueChange={(key) => setCardAttribute(index, key)}
              >
                <SelectTrigger
                  id={`card-attribute-${index}`}
                  aria-label={index === 0 ? 'First card attribute' : 'Second card attribute'}
                  className='w-48'
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={NO_ATTRIBUTE}>Nothing</SelectItem>
                  {isUnknown && (
                    <SelectItem value={value}>{unknownAttributeLabel(value)}</SelectItem>
                  )}
                  {cardOptions.map((attribute) => (
                    <SelectItem key={attribute.key} value={attribute.key}>
                      {attribute.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )
          })}
        </div>
      </SettingRow>

      <SettingRow
        id='time-limit'
        label='Time limit of a run'
        description='Seconds, 1 to 300. The run stops with the best result it found by then.'
      >
        <NumberInput
          id='time-limit'
          min={1}
          max={300}
          className='w-24'
          value={config.timeLimitSeconds}
          onValueChange={(value) => onChange({ timeLimitSeconds: value ?? Number.NaN })}
        />
      </SettingRow>
    </SettingsSection>
  )
}
