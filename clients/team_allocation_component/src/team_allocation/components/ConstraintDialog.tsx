import {
  Button,
  cn,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Input,
  Label,
  MultiSelect,
  RadioGroup,
  RadioGroupItem,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@tumaet/prompt-ui-components'
import { Loader2 } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import type {
  AttributeDef,
  AttributeValue,
  ConstraintInput,
  ConstraintOperator,
  MatchingTeam,
  ValueList,
} from '../interfaces/matching'
import {
  OPERATOR_LABELS,
  operatorsFor,
  TEAM_SIZE_KEY,
  unknownAttributeLabel,
  validateConstraintInput,
} from '../utils/constraintFormat'
import { constraintSentence } from '../utils/constraintSentence'
import { levelLabel } from '../utils/level'
import { NumberInput } from './NumberInput'

interface ConstraintDialogProps {
  initial: ConstraintInput
  isNew: boolean
  // The projects it applies to, shown when there is no project picker
  scope?: string
  attributes: AttributeDef[]
  isPending: boolean
  onSubmit: (input: ConstraintInput) => void
  onClose: () => void
  // Offers a project picker instead of the fixed scope
  teams?: MatchingTeam[]
  // Live numbers under the preview of a complete rule
  facts?: (input: ConstraintInput) => ReactNode
  // The phase's country lists, for "is in list"
  valueLists?: ValueList[]
}

const LEVEL_VALUES: AttributeValue[] = [1, 2, 3, 4, 5].map((level) => ({
  value: String(level),
  label: levelLabel(level),
  count: 0,
}))

const STRICTNESS = [
  { value: 'hard', label: 'Hard', hint: 'Must always hold' },
  { value: 'soft', label: 'Soft', hint: 'Met where possible' },
]

// Inputs and selects here have no invalid style of their own
const INVALID = 'aria-[invalid=true]:border-destructive'

const MAX_PILLS = 40
const PROJECT_SEARCH_FROM = 13

// Mount it only while open, so every opening starts from the given constraint
export const ConstraintDialog = ({
  initial,
  isNew,
  scope,
  attributes,
  isPending,
  onSubmit,
  onClose,
  teams,
  facts,
  valueLists = [],
}: ConstraintDialogProps) => {
  const [input, setInput] = useState<ConstraintInput>(initial)
  const [submitted, setSubmitted] = useState(false)
  const [projectQuery, setProjectQuery] = useState('')
  const update = (patch: Partial<ConstraintInput>) =>
    setInput((current) => ({ ...current, ...patch }))

  const choosable = attributes.filter((a) => a.key !== TEAM_SIZE_KEY)
  const attribute = choosable.find((a) => a.key === input.attributeKey)
  const isTeamSize = input.attributeKey === TEAM_SIZE_KEY
  // A constraint can outlive its attribute, for example a deleted skill
  const isUnknown = input.attributeKey !== '' && !isTeamSize && !attribute
  const values = attribute?.values.length
    ? attribute.values
    : attribute?.type === 'level'
      ? LEVEL_VALUES
      : []

  const error = validateConstraintInput(input)
  const ruleIncomplete =
    !input.attributeKey ||
    (!isTeamSize && (input.operator === 'in' ? input.values.length === 0 : !input.value.trim()))
  // The validator checks the rule, then the bounds, then the weight: show its message there
  const errorAt =
    !submitted || !error
      ? null
      : ruleIncomplete
        ? 'rule'
        : validateConstraintInput({ ...input, hard: true })
          ? 'bounds'
          : 'weight'

  const firstName = teams?.find((t) => t.id === input.teamIds[0])?.name ?? scope
  const subject =
    input.teamIds.length === 0
      ? 'Every project'
      : input.teamIds.length === 1 && firstName
        ? firstName
        : 'Each selected project'
  const sentence = constraintSentence(input, attributes, subject, valueLists)

  const q = projectQuery.trim().toLowerCase()
  const shownTeams = (teams ?? []).filter((t) => !q || t.name.toLowerCase().includes(q))

  const chooseAttribute = (attributeKey: string) => {
    const next = choosable.find((a) => a.key === attributeKey)
    update({
      attributeKey,
      operator: operatorsFor(next).includes(input.operator) ? input.operator : 'eq',
      value: '',
      values: [],
      // The team size counts every member anyway
      ...(attributeKey === TEAM_SIZE_KEY && { every: false }),
    })
  }

  const valueField = () => {
    if (input.operator === 'in')
      return (
        <MultiSelect
          // Remounts per attribute, the select keeps its own selection
          key={input.attributeKey}
          id='constraint-value'
          options={values.map((v) => ({ value: v.value, label: v.label }))}
          defaultValue={input.values}
          onValueChange={(chosen) => update({ values: chosen })}
          placeholder='Choose values'
          maxCount={2}
          aria-invalid={errorAt === 'rule' && !!input.attributeKey}
        />
      )
    if (input.operator === 'inList')
      return (
        <Select value={input.value} onValueChange={(value) => update({ value })}>
          <SelectTrigger
            id='constraint-value'
            className={INVALID}
            aria-invalid={errorAt === 'rule' && !!input.attributeKey}
          >
            <SelectValue
              placeholder={valueLists.length ? 'Choose a list' : 'No country lists yet'}
            />
          </SelectTrigger>
          <SelectContent>
            {valueLists.map((list) => (
              <SelectItem key={list.id} value={list.id}>
                {list.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )
    if (values.length > 0 || !input.attributeKey)
      return (
        <Select
          value={input.value}
          disabled={!input.attributeKey}
          onValueChange={(value) => update({ value })}
        >
          <SelectTrigger
            id='constraint-value'
            className={INVALID}
            aria-invalid={errorAt === 'rule' && !!input.attributeKey}
          >
            <SelectValue placeholder='Choose a value' />
          </SelectTrigger>
          <SelectContent>
            {values.map((v) => (
              <SelectItem key={v.value} value={v.value}>
                {v.label}
                {v.count > 0 && ` (${v.count})`}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )
    return (
      <Input
        id='constraint-value'
        className={INVALID}
        placeholder='Value'
        aria-invalid={errorAt === 'rule'}
        value={input.value}
        onChange={(e) => update({ value: e.target.value })}
      />
    )
  }

  const toggleTeam = (id: string) =>
    update({
      teamIds: input.teamIds.includes(id)
        ? input.teamIds.filter((t) => t !== id)
        : [...input.teamIds, id],
    })

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className='max-h-[90vh] overflow-y-auto sm:max-w-xl'>
        <DialogHeader>
          <DialogTitle>{isNew ? 'Add constraint' : 'Edit constraint'}</DialogTitle>
          <DialogDescription>Limits how many students of a kind a project gets.</DialogDescription>
        </DialogHeader>

        <form
          id='constraint-form'
          className='flex flex-col gap-5'
          onSubmit={(e) => {
            e.preventDefault()
            setSubmitted(true)
            if (error) return
            const isIn = input.operator === 'in'
            onSubmit({
              ...input,
              value: isTeamSize || isIn ? '' : input.value.trim(),
              values: isIn ? input.values : [],
            })
          }}
        >
          <Section title='Which projects'>
            {teams ? (
              <>
                {teams.length >= PROJECT_SEARCH_FROM && (
                  <Input
                    className='h-8'
                    placeholder='Search projects'
                    aria-label='Search projects'
                    value={projectQuery}
                    onChange={(event) => setProjectQuery(event.target.value)}
                  />
                )}
                <div className='flex max-h-36 flex-wrap gap-1.5 overflow-auto'>
                  <Pill on={input.teamIds.length === 0} onClick={() => update({ teamIds: [] })}>
                    All projects
                  </Pill>
                  {shownTeams.slice(0, MAX_PILLS).map((team) => (
                    <Pill
                      key={team.id}
                      on={input.teamIds.includes(team.id)}
                      onClick={() => toggleTeam(team.id)}
                    >
                      {team.name}
                    </Pill>
                  ))}
                  {shownTeams.length > MAX_PILLS && (
                    <span className='self-center text-xs text-muted-foreground'>
                      {shownTeams.length - MAX_PILLS} more, search to find them
                    </span>
                  )}
                </div>
              </>
            ) : (
              <p className='text-sm'>{input.teamIds.length === 0 ? 'Every project' : scope}</p>
            )}
          </Section>

          <Section title='Which students'>
            <div className={cn('grid gap-2', !isTeamSize && 'sm:grid-cols-[1fr_8rem_1fr]')}>
              <Label htmlFor='constraint-attribute' className='sr-only'>
                Attribute
              </Label>
              <Select value={input.attributeKey} onValueChange={chooseAttribute}>
                <SelectTrigger
                  id='constraint-attribute'
                  className={INVALID}
                  aria-invalid={errorAt === 'rule' && !input.attributeKey}
                >
                  <SelectValue placeholder='Choose an attribute' />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={TEAM_SIZE_KEY}>All students (team size)</SelectItem>
                  {isUnknown && (
                    <SelectItem value={input.attributeKey}>
                      {unknownAttributeLabel(input.attributeKey)}
                    </SelectItem>
                  )}
                  {choosable.map((a) => (
                    <SelectItem key={a.key} value={a.key}>
                      {a.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>

              {!isTeamSize && (
                <>
                  <Label htmlFor='constraint-operator' className='sr-only'>
                    Operator
                  </Label>
                  <Select
                    value={input.operator}
                    disabled={!input.attributeKey}
                    onValueChange={(operator) =>
                      update({ operator: operator as ConstraintOperator })
                    }
                  >
                    <SelectTrigger id='constraint-operator'>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {operatorsFor(attribute).map((operator) => (
                        <SelectItem key={operator} value={operator}>
                          {OPERATOR_LABELS[operator]}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>

                  <Label htmlFor='constraint-value' className='sr-only'>
                    Value
                  </Label>
                  {valueField()}
                </>
              )}
            </div>
            {errorAt === 'rule' && <ErrorText>{error}</ErrorText>}
          </Section>

          <Section title='How many per project'>
            {!isTeamSize && (
              <div className='flex flex-wrap gap-1.5'>
                <Pill
                  on={!input.every}
                  onClick={() => update({ every: false, min: input.min ?? 1 })}
                >
                  A number of members
                </Pill>
                <Pill
                  on={input.every}
                  onClick={() => update({ every: true, min: null, max: null })}
                >
                  Every member
                </Pill>
              </div>
            )}
            {input.every ? (
              <p className='text-sm text-muted-foreground'>
                Every member must match. A member without a value does not.
              </p>
            ) : (
              <div className='flex flex-wrap items-center gap-x-2 gap-y-2 text-sm'>
                <Label htmlFor='constraint-min' className='font-normal'>
                  At least
                </Label>
                <NumberInput
                  id='constraint-min'
                  className={cn('w-20', INVALID)}
                  min={0}
                  placeholder='0'
                  aria-invalid={errorAt === 'bounds'}
                  value={input.min}
                  onValueChange={(min) => update({ min })}
                />
                <Label htmlFor='constraint-max' className='font-normal'>
                  and at most
                </Label>
                <NumberInput
                  id='constraint-max'
                  className={cn('w-24', INVALID)}
                  min={0}
                  placeholder='no limit'
                  aria-invalid={errorAt === 'bounds'}
                  value={input.max}
                  onValueChange={(max) => update({ max })}
                />
                <span>students</span>
              </div>
            )}
            {errorAt === 'bounds' && <ErrorText>{error}</ErrorText>}
          </Section>

          <Section title='Hard or soft'>
            <RadioGroup
              value={input.hard ? 'hard' : 'soft'}
              onValueChange={(value) => update({ hard: value === 'hard' })}
              className='grid-cols-2'
            >
              {STRICTNESS.map((option) => (
                <Label
                  key={option.value}
                  htmlFor={`constraint-${option.value}`}
                  className='flex cursor-pointer items-start gap-2.5 rounded-md border p-3 font-normal leading-snug has-[[data-state=checked]]:border-primary'
                >
                  <RadioGroupItem
                    id={`constraint-${option.value}`}
                    value={option.value}
                    aria-label={option.label}
                    aria-describedby={`constraint-${option.value}-hint`}
                    className='mt-0.5'
                  />
                  <span className='flex flex-col gap-0.5'>
                    <span className='font-medium'>{option.label}</span>
                    <span
                      id={`constraint-${option.value}-hint`}
                      className='text-xs text-muted-foreground'
                    >
                      {option.hint}
                    </span>
                  </span>
                </Label>
              ))}
            </RadioGroup>
            {!input.hard && (
              <div className='flex items-center gap-2 text-sm'>
                <Label htmlFor='constraint-weight' className='font-normal'>
                  Weight
                </Label>
                <NumberInput
                  id='constraint-weight'
                  className={cn('w-20', INVALID)}
                  min={1}
                  max={100}
                  aria-invalid={errorAt === 'weight'}
                  value={input.weight}
                  onValueChange={(weight) => update({ weight: weight ?? Number.NaN })}
                />
                <span className='text-muted-foreground'>1 to 100, higher matters more</span>
              </div>
            )}
            {errorAt === 'weight' && <ErrorText>{error}</ErrorText>}
          </Section>

          <div className='rounded-md bg-muted px-3 py-2.5 text-sm'>
            {sentence ? (
              <>
                <p className='font-medium'>{sentence}</p>
                {facts && <p className='mt-1 text-muted-foreground'>{facts(input)}</p>}
              </>
            ) : (
              <p className='text-muted-foreground'>Choose students and a count to see the rule.</p>
            )}
          </div>
        </form>

        <DialogFooter>
          <Button variant='outline' onClick={onClose}>
            Cancel
          </Button>
          <Button type='submit' form='constraint-form' disabled={isPending}>
            {isPending && <Loader2 className='mr-2 h-4 w-4 animate-spin' />}
            {isNew ? 'Add' : 'Save'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

const Section = ({ title, children }: { title: string; children: ReactNode }) => (
  <section className='flex flex-col gap-2'>
    <h3 className='text-sm font-medium'>{title}</h3>
    {children}
  </section>
)

const ErrorText = ({ children }: { children: ReactNode }) => (
  <p role='alert' className='text-sm text-destructive'>
    {children}
  </p>
)

const Pill = ({
  on,
  onClick,
  children,
}: {
  on: boolean
  onClick: () => void
  children: ReactNode
}) => (
  <button
    type='button'
    aria-pressed={on}
    onClick={onClick}
    className={cn(
      'rounded-full border px-3 py-0.5 text-sm transition-colors',
      on
        ? 'border-primary bg-primary text-primary-foreground'
        : 'border-border text-foreground hover:bg-muted',
    )}
  >
    {children}
  </button>
)
