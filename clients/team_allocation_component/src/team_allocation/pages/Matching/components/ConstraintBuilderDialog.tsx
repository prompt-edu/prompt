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
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Switch,
} from '@tumaet/prompt-ui-components'
import { type ReactNode, useState } from 'react'
import type { ConstraintInput, ConstraintOperator } from '../../../interfaces/matching'
import { isNotFound } from '../../../network/matching/matchingApi'
import { useSaveConstraint } from '../../../network/matching/useMatching'
import { useMatchingData, useMatchingSettings } from '../MatchingContext'
import { studentMatches, TEAM_SIZE_KEY } from '../utils/constraints'
import { useMatchingUiStore } from '../zustand/useMatchingUiStore'
import { toInput } from './ConstraintSummaryDialog'

const MAX_PILLS = 40
const PROJECT_SEARCH_FROM = 13

const OPERATOR_LABELS: Record<ConstraintOperator, string> = {
  eq: 'is',
  neq: 'is not',
  gte: 'at least',
  lte: 'at most',
}

const parseBound = (raw: string): number | null => {
  const value = Number(raw)
  return raw.trim() === '' || !Number.isFinite(value) ? null : Math.max(0, Math.floor(value))
}

const operatorsFor = (type: string | undefined): ConstraintOperator[] =>
  type === 'level' || type === 'number' ? ['gte', 'lte', 'eq'] : ['eq', 'neq']

/** Projects, attribute, operator, value, bounds, hard or soft and weight of a matching constraint. */
export const ConstraintBuilderDialog = ({
  teamId,
  constraintId,
}: {
  teamId?: string
  constraintId?: string
}) => {
  const { workspace } = useMatchingData()
  const { phaseId } = useMatchingSettings()
  const set = useMatchingUiStore((s) => s.set)
  const save = useSaveConstraint(phaseId)
  const existing = workspace.constraints.find((c) => c.id === constraintId)
  const firstAttribute = workspace.attributes[0]

  const [input, setInput] = useState<ConstraintInput>(() =>
    existing
      ? toInput(existing)
      : {
          teamIds: teamId ? [teamId] : [],
          attributeKey: firstAttribute?.key ?? TEAM_SIZE_KEY,
          operator: operatorsFor(firstAttribute?.type)[0],
          value: firstAttribute?.values[0]?.value ?? '',
          min: 1,
          max: null,
          hard: false,
          weight: 50,
          origin: 'matching',
          active: true,
        },
  )
  const [projectQuery, setProjectQuery] = useState('')
  const [minText, setMinText] = useState(input.min?.toString() ?? '')
  const [maxText, setMaxText] = useState(input.max?.toString() ?? '')
  const [error, setError] = useState<string | null>(null)

  const attribute = workspace.attributes.find((a) => a.key === input.attributeKey)
  const isSize = input.attributeKey === TEAM_SIZE_KEY
  const fitting = workspace.students.filter((s) => studentMatches(s, input)).length
  const q = projectQuery.trim().toLowerCase()
  const projects = workspace.teams.filter((t) => !q || t.name.toLowerCase().includes(q))
  const back = () => set({ dialog: { type: 'constraints' } })

  const update = (patch: Partial<ConstraintInput>) =>
    setInput((current) => ({ ...current, ...patch }))

  const chooseAttribute = (key: string) => {
    const next = workspace.attributes.find((a) => a.key === key)
    update({
      attributeKey: key,
      operator: operatorsFor(next?.type)[0],
      value: next?.values[0]?.value ?? '',
    })
  }

  const toggleTeam = (id: string) =>
    update({
      teamIds: input.teamIds.includes(id)
        ? input.teamIds.filter((t) => t !== id)
        : [...input.teamIds, id],
    })

  const submit = () => {
    const min = parseBound(minText)
    const max = parseBound(maxText)
    if (min === null && max === null) return setError('Enter a lower or an upper bound.')
    if (min !== null && max !== null && max < min) {
      return setError('The upper bound must be at least the lower bound.')
    }
    if (!isSize && input.value.trim() === '') return setError('Choose a value.')
    const weight = Math.min(100, Math.max(1, Math.round(input.weight)))
    // The id comes from the prop: a co-editor may have deleted the constraint in the meantime
    save.mutate(
      { id: constraintId, input: { ...input, min, max, weight } },
      { onSuccess: back, onError: (e) => isNotFound(e) && back() },
    )
  }

  return (
    <Dialog open onOpenChange={(open) => !open && back()}>
      <DialogContent className='max-h-[90vh] max-w-xl overflow-auto'>
        <DialogHeader>
          <DialogTitle>{constraintId ? 'Edit Constraint' : 'Constraint Builder'}</DialogTitle>
          <DialogDescription>
            Counts the students of a project who match a filter and keeps that number within bounds.
          </DialogDescription>
        </DialogHeader>

        <section className='flex flex-col gap-2'>
          <h3 className='text-sm font-semibold'>Projects</h3>
          <p className='text-xs text-muted-foreground'>
            Select the projects this constraint applies to.
            {input.teamIds.length > 0 && ` ${input.teamIds.length} selected.`}
          </p>
          {workspace.teams.length >= PROJECT_SEARCH_FROM && (
            <Input
              className='h-8'
              placeholder='Search projects'
              aria-label='Search projects'
              value={projectQuery}
              onChange={(event) => setProjectQuery(event.target.value)}
            />
          )}
          <div className='flex max-h-40 flex-wrap gap-1.5 overflow-auto'>
            <Pill on={input.teamIds.length === 0} onClick={() => update({ teamIds: [] })}>
              <i>All projects</i>
            </Pill>
            {projects.slice(0, MAX_PILLS).map((team) => (
              <Pill
                key={team.id}
                on={input.teamIds.includes(team.id)}
                onClick={() => toggleTeam(team.id)}
              >
                {team.name}
              </Pill>
            ))}
            {projects.length > MAX_PILLS && (
              <span className='text-xs text-muted-foreground'>
                {projects.length - MAX_PILLS} more, search to find them
              </span>
            )}
          </div>
        </section>

        <section className='flex flex-col gap-2'>
          <h3 className='text-sm font-semibold'>Constraint function</h3>
          <div className='grid grid-cols-[repeat(auto-fit,minmax(140px,1fr))] gap-2'>
            <div className='flex flex-col gap-1'>
              <Label className='text-xs text-muted-foreground'>Property</Label>
              <Select value={input.attributeKey} onValueChange={chooseAttribute}>
                <SelectTrigger aria-label='Property'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={TEAM_SIZE_KEY}>Team size</SelectItem>
                  {workspace.attributes.map((a) => (
                    <SelectItem key={a.key} value={a.key}>
                      {a.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            {!isSize && (
              <>
                <div className='flex flex-col gap-1'>
                  <Label className='text-xs text-muted-foreground'>Operator</Label>
                  <Select
                    value={input.operator}
                    onValueChange={(value) => update({ operator: value as ConstraintOperator })}
                  >
                    <SelectTrigger aria-label='Operator'>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {operatorsFor(attribute?.type).map((op) => (
                        <SelectItem key={op} value={op}>
                          {OPERATOR_LABELS[op]}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
                <div className='flex flex-col gap-1'>
                  <Label className='text-xs text-muted-foreground'>Value</Label>
                  {attribute?.values.length ? (
                    <Select value={input.value} onValueChange={(value) => update({ value })}>
                      <SelectTrigger aria-label='Value'>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {attribute.values.map((v) => (
                          <SelectItem key={v.value} value={v.value}>
                            {v.label} ({v.count})
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  ) : (
                    <Input
                      aria-label='Value'
                      value={input.value}
                      onChange={(event) => update({ value: event.target.value })}
                    />
                  )}
                </div>
              </>
            )}
          </div>
          <p className='text-sm'>
            Students that fulfill this constraint function: <b>{fitting}</b> of{' '}
            {workspace.students.length}
          </p>
        </section>

        <section className='flex flex-col gap-2'>
          <h3 className='text-sm font-semibold'>Threshold</h3>
          <p className='text-xs text-muted-foreground'>
            Minimum and maximum number of matching students per project.
          </p>
          <div className='flex flex-wrap items-center gap-2 text-sm'>
            <Input
              className='w-20'
              type='number'
              min={0}
              placeholder='min'
              aria-label='Lower bound'
              value={minText}
              onChange={(event) => setMinText(event.target.value)}
            />
            <span>≤ matching students ≤</span>
            <Input
              className='w-20'
              type='number'
              min={0}
              placeholder='max'
              aria-label='Upper bound'
              value={maxText}
              onChange={(event) => setMaxText(event.target.value)}
            />
          </div>
        </section>

        <div className='flex items-center justify-between gap-3'>
          <div>
            <Label htmlFor='constraint-hard' className='font-semibold'>
              Hard constraint
            </Label>
            <p className='text-xs text-muted-foreground'>
              Hard: must hold, or the run reports it. Soft: the solver tries, misses are shown.
            </p>
          </div>
          <Switch
            id='constraint-hard'
            checked={input.hard}
            onCheckedChange={(hard) => update({ hard })}
          />
        </div>
        {!input.hard && (
          <div className='flex items-center justify-between gap-3'>
            <Label htmlFor='constraint-weight'>Weight (1 to 100)</Label>
            <Input
              id='constraint-weight'
              className='w-24'
              type='number'
              min={1}
              max={100}
              value={input.weight}
              onChange={(event) => update({ weight: Number(event.target.value) })}
            />
          </div>
        )}
        {error && (
          <p role='alert' className='text-sm text-red-600'>
            {error}
          </p>
        )}

        <DialogFooter className='gap-2'>
          <Button variant='outline' onClick={back}>
            Cancel
          </Button>
          <Button disabled={save.isPending} onClick={submit}>
            {constraintId ? 'Save Constraint' : 'Add Constraint'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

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
      'rounded-full px-3 py-0.5 text-[13px]',
      on
        ? 'bg-blue-100 font-semibold text-blue-700 dark:bg-blue-950 dark:text-blue-300'
        : 'bg-muted',
    )}
  >
    {children}
  </button>
)
