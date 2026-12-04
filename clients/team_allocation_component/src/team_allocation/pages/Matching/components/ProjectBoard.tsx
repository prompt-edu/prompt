import { Droppable } from '@hello-pangea/dnd'
import {
  Button,
  cn,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@tumaet/prompt-ui-components'
import { Plus } from 'lucide-react'
import { memo, useMemo } from 'react'
import type { CardView } from '../hooks/useBoardModel'
import { useMatchingData, useMatchingSettings } from '../MatchingContext'
import { averageLevel, averageRank, studentName, type TeamState } from '../utils/board'
import { useMatchingUiStore } from '../zustand/useMatchingUiStore'
import { StudentCard } from './StudentCard'
import { OpenChips, SeverityIcon, sizeText } from './TeamStatus'

export const teamDroppableId = (teamId: string) => `team:${teamId}`

// Beyond this many projects the columns wrap instead of scrolling sideways
const WRAP_FROM = 13

const ProjectColumn = memo(function ProjectColumnView({
  state,
  views,
  compact,
}: {
  state: TeamState
  views: CardView[]
  compact: boolean
}) {
  const set = useMatchingUiStore((s) => s.set)
  return (
    <section
      aria-label={state.team.name}
      className='flex min-w-0 flex-col gap-1.5 rounded-lg bg-muted p-2'
    >
      <div className='flex items-center gap-1.5 px-1 py-0.5'>
        <h3 className='min-w-0 flex-1 break-words text-base font-bold'>{state.team.name}</h3>
        <span className='whitespace-nowrap rounded-full bg-background px-2 text-[13px] tabular-nums'>
          {sizeText(state)}
        </span>
        <SeverityIcon state={state} />
        <Button
          variant='ghost'
          size='icon'
          className='size-6'
          aria-label={`Add a constraint for ${state.team.name}`}
          onClick={() => set({ dialog: { type: 'builder', teamId: state.team.id } })}
        >
          <Plus className='size-4' />
        </Button>
      </div>
      <div className='px-1'>
        <OpenChips state={state} />
      </div>
      <Droppable droppableId={teamDroppableId(state.team.id)}>
        {(provided, snapshot) => (
          <div
            ref={provided.innerRef}
            {...provided.droppableProps}
            className={cn(
              'flex min-h-10 flex-col gap-1.5 rounded-md',
              snapshot.isDraggingOver &&
                'outline-2 -outline-offset-2 outline-dashed outline-blue-500',
            )}
          >
            {views.map((view, index) => (
              <StudentCard
                key={view.student.courseParticipationId}
                view={view}
                index={index}
                teamId={state.team.id}
                compact={compact}
              />
            ))}
            {provided.placeholder}
          </div>
        )}
      </Droppable>
    </section>
  )
})

const ProjectTable = ({ visible }: { visible: TeamState[] }) => {
  const { config } = useMatchingSettings()
  const set = useMatchingUiStore((s) => s.set)
  const showLevel = config.levelSource !== 'none'
  return (
    <div className='overflow-x-auto rounded-lg border'>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Project</TableHead>
            <TableHead>Size</TableHead>
            <TableHead>Open constraints</TableHead>
            {showLevel && <TableHead className='text-center'>Avg level</TableHead>}
            {config.surveyEnabled && <TableHead className='text-center'>Avg pref rank</TableHead>}
            <TableHead className='text-center'>Status</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {visible.map((state) => {
            const level = averageLevel(state.members)
            const rank = averageRank(state.members, state.team.id)
            return (
              <Droppable key={state.team.id} droppableId={teamDroppableId(state.team.id)}>
                {(provided, snapshot) => (
                  <TableRow
                    ref={provided.innerRef}
                    {...provided.droppableProps}
                    className={cn(snapshot.isDraggingOver && 'bg-blue-50 dark:bg-blue-950')}
                  >
                    <TableCell>
                      <button
                        type='button'
                        className='text-left font-semibold hover:underline'
                        title='Show this project as cards'
                        onClick={() => set({ density: 'cards', search: state.team.name })}
                      >
                        {state.team.name}
                      </button>
                    </TableCell>
                    <TableCell className='tabular-nums'>{sizeText(state)}</TableCell>
                    <TableCell>
                      <OpenChips state={state} />
                      {state.evaluation.severity === 'ok' && (
                        <span className='text-muted-foreground'>none</span>
                      )}
                    </TableCell>
                    {showLevel && (
                      <TableCell className='text-center tabular-nums'>
                        {level === null ? '-' : level.toFixed(1)}
                      </TableCell>
                    )}
                    {config.surveyEnabled && (
                      <TableCell className='text-center tabular-nums'>
                        {rank === null ? '-' : rank.toFixed(1)}
                      </TableCell>
                    )}
                    <TableCell>
                      <div className='flex justify-center'>
                        <SeverityIcon state={state} />
                      </div>
                      <div className='hidden'>{provided.placeholder}</div>
                    </TableCell>
                  </TableRow>
                )}
              </Droppable>
            )
          })}
        </TableBody>
      </Table>
    </div>
  )
}

/** The teams the board shows after the project search and the open constraints filter. */
export const useVisibleTeams = (): TeamState[] => {
  const { workspace, model } = useMatchingData()
  const search = useMatchingUiStore((s) => s.search)
  const onlyOpen = useMatchingUiStore((s) => s.onlyOpen)
  return useMemo(() => {
    const query = search.trim().toLowerCase()
    return workspace.teams
      .map((team) => model.teams.get(team.id))
      .filter((state): state is TeamState => !!state)
      .filter(
        (state) =>
          (!onlyOpen || state.evaluation.severity !== 'ok') &&
          (!query ||
            state.team.name.toLowerCase().includes(query) ||
            state.members.some((m) => studentName(m).toLowerCase().includes(query))),
      )
  }, [workspace.teams, model.teams, search, onlyOpen])
}

/** The projects as columns of cards, compact rows or a table, filtered by search and status. */
export const ProjectBoard = () => {
  const { workspace, model } = useMatchingData()
  const density = useMatchingUiStore((s) => s.density)
  const visible = useVisibleTeams()

  if (!visible.length) {
    return (
      <div className='py-6 text-center text-sm text-muted-foreground'>
        {workspace.teams.length
          ? 'No project matches the current filter.'
          : 'There are no projects yet. Add them in Settings.'}
      </div>
    )
  }
  if (density === 'table') return <ProjectTable visible={visible} />

  return (
    <div
      className={cn(
        'grid items-start gap-2.5',
        workspace.teams.length >= WRAP_FROM
          ? 'grid-cols-[repeat(auto-fill,minmax(240px,1fr))]'
          : 'auto-cols-[minmax(270px,1fr)] grid-flow-col overflow-x-auto pb-1.5',
      )}
    >
      {visible.map((state) => (
        <ProjectColumn
          key={state.team.id}
          state={state}
          views={model.views.get(state.team.id) ?? []}
          compact={density === 'compact'}
        />
      ))}
    </div>
  )
}
