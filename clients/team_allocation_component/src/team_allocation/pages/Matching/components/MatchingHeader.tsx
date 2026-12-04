import {
  Badge,
  Button,
  Checkbox,
  cn,
  Input,
  Label,
  ProfilePicture,
  Progress,
  ToggleGroup,
  ToggleGroupItem,
} from '@tumaet/prompt-ui-components'
import type { ReactNode } from 'react'
import type { Actor } from '../../../interfaces/matching'
import {
  type StreamStatus,
  useDiscardRun,
  useMatchingWorkspace,
} from '../../../network/matching/useMatching'
import { plural } from '../../../utils/plural'
import { useMatchingData, useMatchingSettings } from '../MatchingContext'
import { canPublish, constraintsChangedSinceRun, workspaceState } from '../utils/status'
import { type Density, useMatchingUiStore } from '../zustand/useMatchingUiStore'

const TONE_CLASS = {
  info: 'border-transparent bg-blue-100 text-blue-700 dark:bg-blue-950 dark:text-blue-300',
  neutral: '',
  warning: 'border-transparent bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300',
  ok: 'border-transparent bg-green-100 text-green-700 dark:bg-green-950 dark:text-green-300',
}

const MAX_AVATARS = 5

const Presence = ({ users }: { users: Actor[] }) => {
  if (!users.length) return null
  const names = users.map((u) => u.name).join(', ')
  return (
    <div className='flex items-center' title={`Editing now: ${names}`}>
      <span className='sr-only'>Editing now: {names}</span>
      {users.slice(0, MAX_AVATARS).map((user, i) => {
        const [firstName = '', ...rest] = user.name.split(' ')
        return (
          <span
            key={user.userId}
            className={cn('rounded-full ring-2 ring-background', i > 0 && '-ml-1.5')}
          >
            <ProfilePicture
              firstName={firstName}
              lastName={rest.join(' ')}
              userId={user.userId}
              size='sm'
            />
          </span>
        )
      })}
      {users.length > MAX_AVATARS && (
        <span className='ml-1 text-xs text-muted-foreground'>+{users.length - MAX_AVATARS}</span>
      )}
    </div>
  )
}

const Banner = ({
  tone = 'info',
  children,
}: {
  tone?: 'info' | 'warning'
  children: ReactNode
}) => (
  <div
    role='status'
    className={cn(
      'flex flex-wrap items-center gap-2.5 rounded-lg px-3 py-2 text-[13px]',
      tone === 'info'
        ? 'bg-blue-50 text-blue-800 dark:bg-blue-950 dark:text-blue-200'
        : 'bg-amber-50 text-amber-800 dark:bg-amber-950 dark:text-amber-200',
    )}
  >
    {children}
  </div>
)

/** Title, state, presence and the main actions, then the banners and the board tools. */
export const MatchingHeader = ({ streamStatus }: { streamStatus: StreamStatus }) => {
  const { workspace, model } = useMatchingData()
  const { phaseId, config } = useMatchingSettings()
  const workspaceQuery = useMatchingWorkspace(phaseId)
  const discardRun = useDiscardRun(phaseId)
  const set = useMatchingUiStore((s) => s.set)
  const dismissedRunId = useMatchingUiStore((s) => s.dismissedRunId)
  const density = useMatchingUiStore((s) => s.density)
  const search = useMatchingUiStore((s) => s.search)
  const onlyOpen = useMatchingUiStore((s) => s.onlyOpen)
  const state = workspaceState(workspace)
  const { summary } = model
  const open = summary.hardOpen + summary.softOpen
  const run = workspace.run
  const runActive = run?.state === 'running' || run?.state === 'done'

  const openDistribute = () => set({ dialog: { type: runActive ? 'distribute' : 'constraints' } })

  return (
    <>
      <div className='flex flex-wrap items-center gap-2'>
        <h1 className='text-2xl font-bold tracking-tight'>Team Matching</h1>
        <Badge variant='outline' className={TONE_CLASS[state.tone]} title={state.title}>
          {state.label}
        </Badge>
        <span className='flex-1' />
        <Presence users={workspace.presence} />
        {open > 0 && (
          <Button
            variant='outline'
            title='Open constraints'
            onClick={() => set({ dialog: { type: 'constraints' } })}
          >
            <span
              className={summary.hardOpen ? 'font-bold text-red-600' : 'font-bold text-amber-600'}
            >
              !
            </span>
            {open} open
          </Button>
        )}
        <Button variant='outline' onClick={() => set({ dialog: { type: 'constraints' } })}>
          Constraints
        </Button>
        <Button onClick={openDistribute}>Distribute Teams</Button>
        <Button
          variant='outline'
          disabled={workspace.unsavedChanges === 0 && workspace.savedVersion !== null}
          title='Write the draft to the allocation. Later phases and tutors see it, students do not.'
          onClick={() => set({ dialog: { type: 'save' } })}
        >
          Save
        </Button>
        <Button
          variant='secondary'
          disabled={!canPublish(workspace)}
          title='Students see their team and get an email'
          onClick={() => set({ dialog: { type: 'publish' } })}
        >
          Publish
        </Button>
      </div>

      {streamStatus === 'offline' && (
        <Banner tone='warning'>Live updates are paused. Reconnecting...</Banner>
      )}
      {workspaceQuery.isError && (
        <Banner tone='warning'>
          <span>Could not refresh the workspace. The board may be out of date.</span>
          <Button
            size='sm'
            variant='outline'
            disabled={workspaceQuery.isFetching}
            onClick={() => workspaceQuery.refetch()}
          >
            Retry
          </Button>
        </Banner>
      )}
      {run?.state === 'running' && (
        <Banner>
          <span>
            Distributing teams, started by {run.startedBy.name}. The draft stays as it is until
            someone applies the proposal.
          </span>
          <Progress value={run.progress * 100} className='h-1.5 w-40' aria-label='Run progress' />
          <Button
            size='sm'
            variant='outline'
            onClick={() => set({ dialog: { type: 'distribute' } })}
          >
            Show
          </Button>
        </Banner>
      )}
      {run?.state === 'done' && (
        <Banner>
          <span>A proposal from the run started by {run.startedBy.name} is ready.</span>
          <Button
            size='sm'
            variant='outline'
            onClick={() => set({ dialog: { type: 'distribute' } })}
          >
            Review proposal
          </Button>
        </Banner>
      )}
      {run?.state === 'failed' && run.id !== dismissedRunId && (
        <Banner tone='warning'>
          <span>
            The run started by {run.startedBy.name} failed
            {run.error ? `: ${run.error}` : '.'}
            {run.diagnosis.issues.length > 0 &&
              ` ${run.diagnosis.issues.length} problem${run.diagnosis.issues.length === 1 ? '' : 's'} found.`}
          </span>
          <Button
            size='sm'
            variant='outline'
            onClick={() => set({ dialog: { type: 'distribute' } })}
          >
            Show details
          </Button>
          <Button
            size='sm'
            variant='ghost'
            onClick={() => {
              set({ dismissedRunId: run.id })
              discardRun.mutate()
            }}
          >
            Dismiss
          </Button>
        </Banner>
      )}
      {!runActive && constraintsChangedSinceRun(workspace) && (
        <Banner>
          <span>
            Constraints or setup changed since the last run. Distribute teams again to apply them.
          </span>
          <Button size='sm' variant='outline' onClick={openDistribute}>
            Distribute Teams
          </Button>
        </Banner>
      )}

      <div className='flex flex-wrap items-center gap-2'>
        <ToggleGroup
          type='single'
          variant='outline'
          size='sm'
          value={density}
          onValueChange={(value) => value && set({ density: value as Density })}
          aria-label='Density'
        >
          <ToggleGroupItem value='cards'>Cards</ToggleGroupItem>
          <ToggleGroupItem value='compact'>Compact</ToggleGroupItem>
          <ToggleGroupItem value='table'>Table</ToggleGroupItem>
        </ToggleGroup>
        <Input
          className='h-8 max-w-60 flex-1'
          placeholder='Search project or student'
          aria-label='Search project or student'
          value={search}
          onChange={(event) => set({ search: event.target.value })}
        />
        <div className='flex items-center gap-1.5'>
          <Checkbox
            id='matching-only-open'
            checked={onlyOpen}
            onCheckedChange={(checked) => set({ onlyOpen: checked === true })}
          />
          <Label htmlFor='matching-only-open' className='font-normal'>
            Only projects with open constraints
          </Label>
        </div>
        <span className='flex-1' />
        <div className='flex flex-wrap gap-x-4 gap-y-1 text-[13px] tabular-nums text-muted-foreground'>
          <span>
            <b className='text-foreground'>{summary.assigned}</b> of {summary.students} assigned
          </span>
          <span>
            <b
              className={cn(
                summary.hardOpen
                  ? 'text-red-600'
                  : summary.softOpen
                    ? 'text-amber-600'
                    : 'text-foreground',
              )}
            >
              {summary.rulesMet}
            </b>{' '}
            of {plural(summary.rulesTotal, 'constraint')} met
          </span>
          {config.surveyEnabled && summary.topThreeShare !== null && (
            <span>
              <b className='text-foreground'>{summary.topThreeShare}%</b> got a top 3 choice
            </span>
          )}
        </div>
      </div>
    </>
  )
}
