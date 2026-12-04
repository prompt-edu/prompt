import {
  Badge,
  Button,
  cn,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  Input,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@tumaet/prompt-ui-components'
import { Check } from 'lucide-react'
import { useMemo, useState } from 'react'
import type { Constraint, ConstraintInput } from '../../../interfaces/matching'
import {
  useDeleteConstraint,
  useSaveConstraint,
  useStartRun,
} from '../../../network/matching/useMatching'
import { plural } from '../../../utils/plural'
import { useMatchingData, useMatchingSettings } from '../MatchingContext'
import type { TeamState } from '../utils/board'
import { appliesTo, ruleLabel } from '../utils/constraints'
import { precheck } from '../utils/precheck'
import { useMatchingUiStore } from '../zustand/useMatchingUiStore'
import { IssueList } from './IssueList'

// Up to this many projects the summary shows one column per project
const MATRIX_UP_TO = 12

export const toInput = (constraint: Constraint): ConstraintInput => ({
  teamIds: constraint.teamIds,
  attributeKey: constraint.attributeKey,
  operator: constraint.operator,
  value: constraint.value,
  min: constraint.min,
  max: constraint.max,
  hard: constraint.hard,
  weight: constraint.weight,
  origin: constraint.origin,
  active: constraint.active,
})

const resultFor = (state: TeamState | undefined, constraintId: string | null) =>
  state?.evaluation.results.find((r) => r.rule.id === constraintId)

const Cell = ({
  state,
  constraintId,
}: {
  state: TeamState | undefined
  constraintId: string | null
}) => {
  const result = resultFor(state, constraintId)
  if (!result) return <TableCell className='text-center text-muted-foreground'>-</TableCell>
  return (
    <TableCell className='text-center tabular-nums' title={`${result.count} now`}>
      {result.state === 'ok' ? (
        <Check className='mx-auto size-4 text-green-600' aria-label={`met, ${result.count} now`} />
      ) : (
        <span className={cn('font-bold', result.rule.hard ? 'text-red-600' : 'text-amber-600')}>
          {result.count}
        </span>
      )}
    </TableCell>
  )
}

const MetIn = ({
  teams,
  constraintId,
  hard,
}: {
  teams: TeamState[]
  constraintId: string | null
  hard: boolean
}) => {
  const results = teams.map((t) => resultFor(t, constraintId)).filter((r) => r !== undefined)
  const met = results.filter((r) => r.state === 'ok').length
  return (
    <TableCell className='text-center'>
      <Badge
        variant='outline'
        className={cn(
          'border-transparent tabular-nums',
          met === results.length
            ? 'bg-green-100 text-green-700 dark:bg-green-950 dark:text-green-300'
            : hard
              ? 'bg-red-100 text-red-700 dark:bg-red-950 dark:text-red-300'
              : 'bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300',
        )}
      >
        {met} / {results.length}
      </Badge>
    </TableCell>
  )
}

/** Constraint x project matrix (or "met in x of y" for many projects), the pre-check and the run. */
export const ConstraintSummaryDialog = () => {
  const { workspace, model } = useMatchingData()
  const { phaseId, attributes, config } = useMatchingSettings()
  const set = useMatchingUiStore((s) => s.set)
  const saveConstraint = useSaveConstraint(phaseId)
  const deleteConstraint = useDeleteConstraint(phaseId)
  const startRun = useStartRun(phaseId)
  const [query, setQuery] = useState('')

  const teams = workspace.teams.map((t) => model.teams.get(t.id)).filter((t): t is TeamState => !!t)
  const matrix = teams.length <= MATRIX_UP_TO
  const sizedTeams = workspace.teams.filter((t) => t.minSize !== null || t.maxSize !== null)
  const sameSize = sizedTeams.every(
    (t) => t.minSize === sizedTeams[0]?.minSize && t.maxSize === sizedTeams[0]?.maxSize,
  )
  const check = useMemo(
    () => precheck(workspace, model.board, model.teams, attributes),
    [workspace, model, attributes],
  )
  const running = workspace.run?.state === 'running'
  const q = query.trim().toLowerCase()
  const rows = workspace.constraints.filter(
    (c) => !q || ruleLabel(c, attributes).toLowerCase().includes(q),
  )

  const toggle = (constraint: Constraint, patch: Partial<ConstraintInput>) =>
    saveConstraint.mutate({ id: constraint.id, input: { ...toInput(constraint), ...patch } })

  const distribute = () =>
    startRun.mutate(undefined, { onSuccess: () => set({ dialog: { type: 'distribute' } }) })

  return (
    <Dialog open onOpenChange={(open) => !open && set({ dialog: null })}>
      <DialogContent className='flex max-h-[90vh] w-[min(1100px,calc(100vw-2rem))] max-w-none flex-col'>
        <DialogHeader className='flex-row flex-wrap items-center justify-between gap-2 pr-8'>
          <div>
            <DialogTitle>Constraint Summary</DialogTitle>
            <DialogDescription>
              Project constraints are set on the project and fixed here. Add more to refine the
              matching.
            </DialogDescription>
          </div>
          <div className='flex gap-2'>
            {!matrix && (
              <Input
                className='h-8 w-48'
                placeholder='Search constraints'
                aria-label='Search constraints'
                value={query}
                onChange={(event) => setQuery(event.target.value)}
              />
            )}
            <Button
              variant='outline'
              size='sm'
              onClick={() => set({ dialog: { type: 'builder' } })}
            >
              + Add Constraint
            </Button>
          </div>
        </DialogHeader>

        <div className='min-h-0 overflow-auto rounded-lg border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Constraint</TableHead>
                <TableHead className='text-center'>Min</TableHead>
                <TableHead className='text-center'>Max</TableHead>
                {matrix ? (
                  teams.map((t) => (
                    <TableHead key={t.team.id} className='text-center' title={t.team.name}>
                      {t.team.name.slice(0, 6)}
                    </TableHead>
                  ))
                ) : (
                  <>
                    <TableHead className='text-center'>Applies to</TableHead>
                    <TableHead className='text-center'>Met in</TableHead>
                  </>
                )}
                <TableHead className='text-center'>Type</TableHead>
                <TableHead className='text-center'>Origin</TableHead>
                <TableHead className='text-center'>Status</TableHead>
                <TableHead />
              </TableRow>
            </TableHeader>
            <TableBody>
              {sizedTeams.length > 0 && !q && (
                <TableRow>
                  <TableCell>Team size</TableCell>
                  <TableCell className='text-center font-bold'>
                    {sameSize ? (sizedTeams[0].minSize ?? '-') : 'varies'}
                  </TableCell>
                  <TableCell className='text-center font-bold'>
                    {sameSize ? (sizedTeams[0].maxSize ?? '-') : 'varies'}
                  </TableCell>
                  {matrix ? (
                    teams.map((t) => <Cell key={t.team.id} state={t} constraintId={null} />)
                  ) : (
                    <>
                      <TableCell className='text-center'>
                        {plural(sizedTeams.length, 'project')}
                      </TableCell>
                      <MetIn teams={teams} constraintId={null} hard />
                    </>
                  )}
                  <TableCell className='text-center'>
                    <Badge variant='destructive'>hard</Badge>
                  </TableCell>
                  <TableCell className='text-center'>
                    <Badge variant='outline'>project</Badge>
                  </TableCell>
                  <TableCell className='text-center'>
                    <Badge variant='outline'>active</Badge>
                  </TableCell>
                  <TableCell />
                </TableRow>
              )}
              {rows.map((constraint) => {
                const editable = constraint.origin === 'matching'
                const applies = constraint.teamIds.length
                  ? plural(constraint.teamIds.length, 'project')
                  : 'all'
                return (
                  <TableRow key={constraint.id} className={cn(!constraint.active && 'opacity-60')}>
                    <TableCell>{ruleLabel(constraint, attributes)}</TableCell>
                    <TableCell className='text-center font-bold'>{constraint.min ?? '-'}</TableCell>
                    <TableCell className='text-center font-bold'>{constraint.max ?? '-'}</TableCell>
                    {constraint.active ? (
                      matrix ? (
                        teams.map((t) => (
                          <Cell key={t.team.id} state={t} constraintId={constraint.id} />
                        ))
                      ) : (
                        <>
                          <TableCell className='text-center'>{applies}</TableCell>
                          <MetIn
                            teams={teams.filter((t) => appliesTo(constraint, t.team.id))}
                            constraintId={constraint.id}
                            hard={constraint.hard}
                          />
                        </>
                      )
                    ) : (
                      (matrix ? teams : [0, 1]).map((_, i) => (
                        <TableCell key={i} className='text-center text-muted-foreground'>
                          -
                        </TableCell>
                      ))
                    )}
                    <TableCell className='text-center'>
                      <button
                        type='button'
                        disabled={!editable}
                        title={
                          editable ? 'Switch between hard and soft' : 'Change it on the project'
                        }
                        onClick={() => toggle(constraint, { hard: !constraint.hard })}
                      >
                        <Badge variant={constraint.hard ? 'destructive' : 'secondary'}>
                          {constraint.hard ? 'hard' : `soft ${constraint.weight}`}
                        </Badge>
                      </button>
                    </TableCell>
                    <TableCell className='text-center'>
                      <Badge variant='outline'>{constraint.origin}</Badge>
                    </TableCell>
                    <TableCell className='text-center'>
                      <button
                        type='button'
                        disabled={!editable}
                        title={editable ? 'Switch on or off' : 'Change it on the project'}
                        onClick={() => toggle(constraint, { active: !constraint.active })}
                      >
                        <Badge variant='outline'>{constraint.active ? 'active' : 'inactive'}</Badge>
                      </button>
                    </TableCell>
                    <TableCell className='whitespace-nowrap text-right'>
                      {editable && (
                        <>
                          <Button
                            variant='ghost'
                            size='sm'
                            onClick={() =>
                              set({ dialog: { type: 'builder', constraintId: constraint.id } })
                            }
                          >
                            Edit
                          </Button>
                          <Button
                            variant='ghost'
                            size='sm'
                            aria-label={`Delete ${ruleLabel(constraint, attributes)}`}
                            onClick={() => deleteConstraint.mutate(constraint.id)}
                          >
                            Delete
                          </Button>
                        </>
                      )}
                    </TableCell>
                  </TableRow>
                )
              })}
              {!rows.length && !sizedTeams.length && (
                <TableRow>
                  <TableCell colSpan={20} className='text-muted-foreground'>
                    No constraints yet.
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </div>

        <div className='flex flex-wrap gap-x-4 gap-y-1 text-[13px] tabular-nums text-muted-foreground'>
          <span>
            <b className='text-foreground'>{check.students}</b>{' '}
            {check.students === 1 ? 'student' : 'students'}
          </span>
          <span>
            <b className='text-foreground'>
              {check.seatsMax === null
                ? `${check.seatsMin}+`
                : `${check.seatsMin} to ${check.seatsMax}`}
            </b>{' '}
            seats in {plural(teams.length, 'project')}
          </span>
          <span>
            <b className='text-foreground'>{check.locked}</b>{' '}
            {check.locked === 1 ? 'locked student stays' : 'locked students stay'}
          </span>
          <span>Waitlist {config.waitlistAllowed ? 'on' : 'off'}</span>
        </div>
        <IssueList issues={check.issues} />

        <div className='flex justify-between gap-2'>
          <Button variant='outline' onClick={() => set({ dialog: null })}>
            Close
          </Button>
          <Button disabled={running || startRun.isPending} onClick={distribute}>
            {running ? 'A run is in progress' : 'Distribute Teams'}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
