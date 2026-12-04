import {
  Alert,
  AlertDescription,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Progress,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@tumaet/prompt-ui-components'
import { type ReactNode, useMemo, useState } from 'react'
import type { ApplyResult, RunStatus } from '../../../interfaces/matching'
import { useApplyRun, useDiscardRun, useStartRun } from '../../../network/matching/useMatching'
import { plural } from '../../../utils/plural'
import { isConflict, serverErrorMessage } from '../../../utils/serverError'
import { useMatchingData, useMatchingSettings } from '../MatchingContext'
import { placementOrigin, studentName } from '../utils/board'
import { compareProposal, RANK_BUCKETS } from '../utils/proposal'
import { useMatchingUiStore } from '../zustand/useMatchingUiStore'
import { IssueList } from './IssueList'

const diagnosisIssues = (run: RunStatus) =>
  run.diagnosis.issues.map((issue) => ({
    message: issue.message,
    tone: run.diagnosis.feasible ? ('warning' as const) : ('error' as const),
  }))

/** Progress of a run, its proposal compared with the draft, and applying it. */
export const DistributeDialog = () => {
  const { workspace, model } = useMatchingData()
  const { phaseId, config } = useMatchingSettings()
  const set = useMatchingUiStore((s) => s.set)
  const apply = useApplyRun(phaseId)
  const discard = useDiscardRun(phaseId)
  const start = useStartRun(phaseId)
  const [confirmStale, setConfirmStale] = useState(false)
  const [applied, setApplied] = useState<ApplyResult | null>(null)
  const [applyError, setApplyError] = useState<string | null>(null)
  const run = workspace.run
  const close = () => set({ dialog: null })

  const comparison = useMemo(
    () =>
      run?.state === 'done' && run.proposal
        ? compareProposal(workspace, run.proposal, model.board)
        : null,
    [run, workspace, model.board],
  )

  const applyProposal = (force: boolean) => {
    if (!run) return
    setApplyError(null)
    apply.mutate(
      { runId: run.id, force },
      {
        onSuccess: (result) => setApplied(result),
        onError: (error) =>
          isConflict(error, 'stale')
            ? setConfirmStale(true)
            : setApplyError(serverErrorMessage(error)),
      },
    )
  }

  let title = 'Distribute Teams'
  let description = ''
  let body: ReactNode = null
  let footer: ReactNode = (
    <Button variant='outline' onClick={close}>
      Close
    </Button>
  )

  if (applied) {
    const kept = applied.kept.flatMap((id) => {
      const student = model.board.studentById.get(id)
      if (!student) return []
      return [
        {
          id,
          name: studentName(student),
          origin: placementOrigin(model.board.placementById.get(id)),
        },
      ]
    })
    title = 'Proposal applied'
    description = 'The draft now holds the proposal. Save to make it visible to later phases.'
    body = (
      <>
        {kept.length > 0 && (
          <Alert>
            <AlertDescription>
              {kept.length} student{kept.length === 1 ? ' was' : 's were'} changed by hand during
              the run and kept their place:
              <ul className='mt-1 list-disc pl-4'>
                {kept.map(({ id, name, origin }) => (
                  <li key={id}>
                    {name}
                    {origin && <span className='text-muted-foreground'> · {origin}</span>}
                  </li>
                ))}
              </ul>
            </AlertDescription>
          </Alert>
        )}
        <ul className='grid grid-cols-2 gap-1 text-sm tabular-nums'>
          <li>Assigned: {applied.stats.assigned}</li>
          {config.waitlistAllowed && <li>Waitlist: {applied.stats.waitlisted}</li>}
          <li>Without team: {applied.stats.unassigned}</li>
          <li>Hard constraints broken: {applied.stats.hardViolations}</li>
        </ul>
      </>
    )
  } else if (run?.state === 'running') {
    title = 'Distributing teams'
    description = `Running, started by ${run.startedBy.name}. The result arrives as a proposal, the draft stays untouched until someone applies it.`
    body = <Progress value={run.progress * 100} aria-label='Run progress' />
    footer = (
      <>
        <Button variant='outline' disabled={discard.isPending} onClick={() => discard.mutate()}>
          Cancel run
        </Button>
        <Button onClick={close}>Keep running in the background</Button>
      </>
    )
  } else if (run?.state === 'done' && comparison) {
    const row = (label: string, draft: string | number, proposed: string | number) => (
      <TableRow key={label}>
        <TableCell>{label}</TableCell>
        <TableCell className='text-center tabular-nums'>{draft}</TableCell>
        <TableCell className='text-center font-bold tabular-nums'>{proposed}</TableCell>
      </TableRow>
    )
    const share = (value: number | null) => (value === null ? '-' : `${value}%`)
    const { before, after } = comparison
    title = 'Proposal'
    description = `From the run started by ${run.startedBy.name}.`
    body = confirmStale ? (
      <Alert variant='destructive'>
        <AlertDescription>
          Constraints, settings or projects changed while the run was going. The proposal does not
          reflect them. Apply it anyway?
        </AlertDescription>
      </Alert>
    ) : (
      <>
        {run.stale && (
          <Alert>
            <AlertDescription>
              Constraints or settings changed since this run started. The proposal is outdated.
            </AlertDescription>
          </Alert>
        )}
        <div className='overflow-auto rounded-lg border'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead />
                <TableHead className='text-center'>Current draft</TableHead>
                <TableHead className='text-center'>Proposal</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {row('Assigned', before.assigned, after.assigned)}
              {config.waitlistAllowed && row('Waitlist', before.waitlisted, after.waitlisted)}
              {row('Without team', before.unplaced, after.unplaced)}
              {row('Hard constraints open', before.hardOpen, after.hardOpen)}
              {row('Soft constraints open', before.softOpen, after.softOpen)}
              {config.surveyEnabled && (
                <>
                  {row(
                    'Got a top 3 choice',
                    share(before.topThreeShare),
                    share(after.topThreeShare),
                  )}
                  {RANK_BUCKETS.map((label, i) =>
                    row(label, comparison.beforeRanks[i], comparison.afterRanks[i]),
                  )}
                </>
              )}
            </TableBody>
          </Table>
        </div>
        <Alert>
          <AlertDescription>
            {plural(comparison.moved, 'student')} would change place and {comparison.kept} would
            stay. Locked students stay, and so does everyone changed by hand since the run started.
          </AlertDescription>
        </Alert>
        <IssueList issues={diagnosisIssues(run)} />
      </>
    )
    footer = (
      <>
        <Button variant='outline' disabled={discard.isPending} onClick={() => discard.mutate()}>
          Discard
        </Button>
        <Button
          disabled={apply.isPending}
          onClick={() =>
            run.stale && !confirmStale ? setConfirmStale(true) : applyProposal(confirmStale)
          }
        >
          {confirmStale ? 'Apply anyway' : 'Apply proposal'}
        </Button>
      </>
    )
  } else if (run?.state === 'failed') {
    title = 'The run failed'
    description = run.error ?? 'The run stopped without a proposal.'
    body = <IssueList issues={diagnosisIssues(run)} />
    footer = (
      <>
        <Button variant='outline' onClick={close}>
          Close
        </Button>
        <Button disabled={start.isPending} onClick={() => start.mutate()}>
          Try again
        </Button>
      </>
    )
  } else {
    description = 'There is no proposal right now. Start a run from the constraint summary.'
    footer = (
      <>
        <Button variant='outline' onClick={close}>
          Close
        </Button>
        <Button onClick={() => set({ dialog: { type: 'constraints' } })}>
          Open constraint summary
        </Button>
      </>
    )
  }

  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className='max-h-[90vh] max-w-xl overflow-auto'>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>
        {body}
        {applyError && (
          <p role='alert' className='text-sm text-red-600'>
            {applyError}
          </p>
        )}
        <DialogFooter className='gap-2'>{footer}</DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
