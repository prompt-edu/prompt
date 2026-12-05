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
  Switch,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@tumaet/prompt-ui-components'
import { Check, Pencil, Plus, Trash2 } from 'lucide-react'
import { type ReactNode, useMemo, useState } from 'react'
import type { Constraint, ConstraintInput, MatchingTeam } from '../../../interfaces/matching'
import {
  useDeleteConstraint,
  useSaveConstraint,
  useStartRun,
} from '../../../network/matching/useMatching'
import { formatTeamSize } from '../../../utils/constraintFormat'
import { plural } from '../../../utils/plural'
import { useMatchingData, useMatchingSettings } from '../MatchingContext'
import type { TeamState } from '../utils/board'
import {
  appliesTo,
  boundsLabel,
  countLabel,
  type RuleResult,
  ruleLabel,
  toRule,
} from '../utils/constraints'
import { precheck } from '../utils/precheck'
import { useMatchingUiStore } from '../zustand/useMatchingUiStore'
import { IssueList } from './IssueList'

// From this many constraints on, the summary offers a search
const SEARCH_FROM = 9
// Open projects named in the status before it says "and N more"
const OPEN_NAMED = 3

export const toInput = (constraint: Constraint): ConstraintInput => ({
  teamIds: constraint.teamIds,
  attributeKey: constraint.attributeKey,
  operator: constraint.operator,
  value: constraint.value,
  values: constraint.values,
  min: constraint.min,
  max: constraint.max,
  every: constraint.every,
  hard: constraint.hard,
  weight: constraint.weight,
  origin: constraint.origin,
  active: constraint.active,
})

interface TeamResult {
  team: MatchingTeam
  result: RuleResult
}

const resultsFor = (teams: TeamState[], constraintId: string | null): TeamResult[] =>
  teams.flatMap((t) => {
    const result = t.evaluation.results.find((r) => r.rule.id === constraintId)
    return result ? [{ team: t.team, result }] : []
  })

const Status = ({ results, hard }: { results: TeamResult[]; hard: boolean }) => {
  if (!results.length) return <span className='text-muted-foreground'>No project</span>
  const open = results.filter((r) => r.result.state !== 'ok')
  const met = `Met in ${results.length - open.length} of ${plural(results.length, 'project')}`
  if (!open.length) {
    return (
      <span className='inline-flex items-center gap-1 text-green-700 dark:text-green-400'>
        <Check className='size-4' aria-hidden />
        {met}
      </span>
    )
  }
  const named = open.slice(0, OPEN_NAMED).map((r) => `${r.team.name} ${countLabel(r.result)}`)
  return (
    <div className='flex flex-col'>
      <span
        className={cn(
          'font-medium',
          hard ? 'text-red-600 dark:text-red-400' : 'text-amber-600 dark:text-amber-400',
        )}
      >
        {met}
      </span>
      <span
        className='text-xs text-muted-foreground'
        title={open.map((r) => `${r.team.name} ${countLabel(r.result)}`).join(', ')}
      >
        {named.join(', ')}
        {open.length > OPEN_NAMED && ` and ${open.length - OPEN_NAMED} more`}
      </span>
    </div>
  )
}

const Type = ({ hard, weight }: { hard: boolean; weight: number }) =>
  hard ? (
    <Badge variant='secondary'>Hard</Badge>
  ) : (
    <span className='inline-flex items-center gap-1.5 whitespace-nowrap'>
      <Badge variant='outline'>Soft</Badge>
      <span className='text-xs text-muted-foreground'>weight {weight}</span>
    </span>
  )

const FromSettings = () => (
  <span className='text-xs text-muted-foreground' title='Change it on the Settings page'>
    From Settings
  </span>
)

/** Every constraint with where it applies and whether the board meets it, the pre-check and the run. */
export const ConstraintSummaryDialog = () => {
  const { workspace, model } = useMatchingData()
  const { phaseId, attributes, config, teamById } = useMatchingSettings()
  const set = useMatchingUiStore((s) => s.set)
  const saveConstraint = useSaveConstraint(phaseId)
  const deleteConstraint = useDeleteConstraint(phaseId)
  const startRun = useStartRun(phaseId)
  const [query, setQuery] = useState('')

  const teams = workspace.teams.map((t) => model.teams.get(t.id)).filter((t): t is TeamState => !!t)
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
  // Hard ones first, otherwise in the order they were added
  const rows = workspace.constraints
    .filter(
      (c) => !q || ruleLabel(toRule(c, workspace.valueLists), attributes).toLowerCase().includes(q),
    )
    .sort((a, b) => Number(b.hard) - Number(a.hard))

  const appliesToLabel = (teamIds: string[]): ReactNode => {
    if (!teamIds.length) return 'All projects'
    const names = teamIds.map((id) => teamById.get(id)?.name ?? 'a deleted project')
    return names.length <= 2 ? (
      names.join(', ')
    ) : (
      <span title={names.join(', ')}>{plural(names.length, 'project')}</span>
    )
  }

  const toggleActive = (constraint: Constraint) =>
    saveConstraint.mutate({
      id: constraint.id,
      input: { ...toInput(constraint), active: !constraint.active },
    })

  const distribute = () =>
    startRun.mutate(undefined, { onSuccess: () => set({ dialog: { type: 'distribute' } }) })

  return (
    <Dialog open onOpenChange={(open) => !open && set({ dialog: null })}>
      <DialogContent className='flex max-h-[90vh] w-[min(64rem,calc(100vw-2rem))] max-w-none flex-col'>
        <DialogHeader className='flex-row flex-wrap items-start justify-between gap-2 pr-8'>
          <div className='flex flex-col gap-1.5'>
            <DialogTitle>Constraint Summary</DialogTitle>
            <DialogDescription>
              Hard constraints must hold, soft ones are met where possible. Project constraints are
              set in Settings.
            </DialogDescription>
          </div>
          <div className='flex gap-2'>
            {workspace.constraints.length >= SEARCH_FROM && (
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
              <Plus className='size-4' />
              Add constraint
            </Button>
          </div>
        </DialogHeader>

        <div className='min-h-0 overflow-auto rounded-lg border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Constraint</TableHead>
                <TableHead>Per project</TableHead>
                <TableHead>Applies to</TableHead>
                <TableHead>Type</TableHead>
                <TableHead>Status</TableHead>
                <TableHead>
                  <span className='sr-only'>Actions</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {sizedTeams.length > 0 && !q && (
                <TableRow>
                  <TableCell className='font-medium'>Team size</TableCell>
                  <TableCell className='tabular-nums'>
                    {sameSize ? formatTeamSize(sizedTeams[0]) : 'varies'}
                  </TableCell>
                  <TableCell>
                    {sizedTeams.length === workspace.teams.length
                      ? 'All projects'
                      : plural(sizedTeams.length, 'project')}
                  </TableCell>
                  <TableCell>
                    <Type hard weight={100} />
                  </TableCell>
                  <TableCell>
                    <Status results={resultsFor(teams, null)} hard />
                  </TableCell>
                  <TableCell className='text-right'>
                    <FromSettings />
                  </TableCell>
                </TableRow>
              )}
              {rows.map((constraint) => {
                const label = ruleLabel(toRule(constraint, workspace.valueLists), attributes)
                return (
                  <TableRow key={constraint.id}>
                    <TableCell
                      className={cn('font-medium', !constraint.active && 'text-muted-foreground')}
                    >
                      {label}
                    </TableCell>
                    <TableCell className='tabular-nums'>{boundsLabel(constraint)}</TableCell>
                    <TableCell>{appliesToLabel(constraint.teamIds)}</TableCell>
                    <TableCell>
                      <Type hard={constraint.hard} weight={constraint.weight} />
                    </TableCell>
                    <TableCell>
                      {constraint.active ? (
                        <Status
                          results={resultsFor(
                            teams.filter((t) => appliesTo(constraint, t.team.id)),
                            constraint.id,
                          )}
                          hard={constraint.hard}
                        />
                      ) : (
                        <span className='text-muted-foreground'>Off</span>
                      )}
                    </TableCell>
                    <TableCell className='text-right'>
                      {constraint.origin === 'matching' ? (
                        <div className='flex items-center justify-end gap-1'>
                          <Switch
                            className='mr-2'
                            checked={constraint.active}
                            aria-label={`Use ${label}`}
                            title={constraint.active ? 'Switch off' : 'Switch on'}
                            onCheckedChange={() => toggleActive(constraint)}
                          />
                          <Button
                            variant='ghost'
                            size='icon'
                            className='size-8'
                            aria-label={`Edit ${label}`}
                            onClick={() =>
                              set({ dialog: { type: 'builder', constraintId: constraint.id } })
                            }
                          >
                            <Pencil className='size-4' />
                          </Button>
                          <Button
                            variant='ghost'
                            size='icon'
                            className='size-8 text-muted-foreground hover:text-destructive'
                            aria-label={`Delete ${label}`}
                            onClick={() => deleteConstraint.mutate(constraint.id)}
                          >
                            <Trash2 className='size-4' />
                          </Button>
                        </div>
                      ) : (
                        <FromSettings />
                      )}
                    </TableCell>
                  </TableRow>
                )
              })}
              {!rows.length && !sizedTeams.length && (
                <TableRow>
                  <TableCell colSpan={6} className='py-6 text-center text-muted-foreground'>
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
