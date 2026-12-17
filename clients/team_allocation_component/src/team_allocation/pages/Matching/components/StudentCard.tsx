import { Draggable } from '@hello-pangea/dnd'
import {
  Button,
  cn,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  ProfilePicture,
} from '@tumaet/prompt-ui-components'
import { Ban, Hand, Lock, MoreHorizontal } from 'lucide-react'
import { type KeyboardEvent, memo } from 'react'
import { LevelBadge } from '../../../components/LevelBadge'
import type { CardView } from '../hooks/useBoardModel'
import { useMatchingSettings } from '../MatchingContext'
import { rankOf, studentName } from '../utils/board'
import { studentMatches, valueLabel } from '../utils/constraints'
import { useMatchingUiStore } from '../zustand/useMatchingUiStore'
import { GenderMark } from './GenderMark'

export const CARD_POPOVER_ID = 'matching-card-popover'
const HOVER_DELAY_MS = 300

let hoverTimer: ReturnType<typeof setTimeout> | undefined

interface StudentCardProps {
  view: CardView
  index: number
  /** The team the card sits in, null in the bottom panel. */
  teamId: string | null
  compact: boolean
  /** Shows the waitlist position in front of the name. */
  showPosition?: boolean
}

export const StudentCard = memo(function StudentCardView({
  view,
  index,
  teamId,
  compact,
  showPosition = false,
}: StudentCardProps) {
  const { config, attributes, teamById, runOps, moveStudent } = useMatchingSettings()
  const { student, locked, excluded, waitlistPosition, waitlistManual } = view
  const id = student.courseParticipationId
  const name = studentName(student)
  const set = useMatchingUiStore((s) => s.set)
  const highlighted = useMatchingUiStore((s) => {
    const h = s.highlight
    return !!h && (teamId === null || h.teamId === teamId) && studentMatches(student, h.rule)
  })
  const popoverOpen = useMatchingUiStore(
    (s) => s.hoverCard?.studentId === id && s.hoverCard.teamId === teamId,
  )

  const showPopover = (element: HTMLElement, delay: number) => {
    if (!teamId) return
    clearTimeout(hoverTimer)
    hoverTimer = setTimeout(
      () => set({ hoverCard: { studentId: id, teamId, anchor: element.getBoundingClientRect() } }),
      delay,
    )
  }
  const hidePopover = () => {
    clearTimeout(hoverTimer)
    if (useMatchingUiStore.getState().hoverCard?.studentId === id) set({ hoverCard: null })
  }

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.target !== event.currentTarget) return
    if (event.key === 'Enter') {
      event.preventDefault()
      set({ detailStudentId: id, hoverCard: null })
    } else if (event.key === 'm' || event.key === 'M') {
      event.preventDefault()
      set({ moveStudentId: id, hoverCard: null })
    }
  }

  const rank = teamId ? rankOf(student, teamId) : null
  const topChoices = [...student.preferences].sort((a, b) => a.rank - b.rank).slice(0, 4)
  const detailLine = config.cardAttributes
    .map((key) =>
      (student.attributes[key] ?? []).map((value) => valueLabel(attributes, key, value)).join(', '),
    )
    .filter(Boolean)
    .join(' · ')
  const prefix = showPosition && waitlistPosition !== null ? `${waitlistPosition}. ` : ''

  const marks = (
    <>
      {locked && (
        <Lock className='size-3.5 shrink-0 text-amber-600' aria-label='Locked to this team' />
      )}
      {excluded > 0 && (
        <span
          className='inline-flex shrink-0 items-center gap-0.5 text-[11px] text-red-600'
          title={`Never in ${excluded} project${excluded === 1 ? '' : 's'}`}
        >
          <Ban className='size-3' aria-hidden />
          {excluded}
        </span>
      )}
      {showPosition && waitlistManual && (
        <Hand className='size-3.5 shrink-0 text-muted-foreground' aria-label='Moved by hand' />
      )}
    </>
  )

  const menu = (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant='ghost'
          size='icon'
          className='size-6 shrink-0'
          aria-label={`Actions for ${name}`}
          onClick={(event) => event.stopPropagation()}
        >
          <MoreHorizontal className='size-4' />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align='end' onClick={(event) => event.stopPropagation()}>
        <DropdownMenuItem onSelect={() => set({ detailStudentId: id })}>
          Open details
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => set({ moveStudentId: id })}>Move to...</DropdownMenuItem>
        {teamId && (
          <>
            <DropdownMenuItem
              onSelect={() =>
                runOps([{ type: 'lock', courseParticipationIds: [id], locked: !locked }])
              }
            >
              {locked ? 'Unlock' : 'Lock to this project'}
            </DropdownMenuItem>
            <DropdownMenuItem
              onSelect={() =>
                runOps([{ type: 'exclude', courseParticipationId: id, teamId, excluded: true }])
              }
            >
              Never in this project
            </DropdownMenuItem>
          </>
        )}
        <DropdownMenuSeparator />
        {config.waitlistAllowed && waitlistPosition === null && (
          <DropdownMenuItem onSelect={() => moveStudent(id, { kind: 'waitlist' })}>
            To waitlist
          </DropdownMenuItem>
        )}
        {(teamId || waitlistPosition !== null) && (
          <DropdownMenuItem onSelect={() => moveStudent(id, { kind: 'pool' })}>
            Remove from {teamId ? 'project' : 'waitlist'}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )

  return (
    <Draggable draggableId={id} index={index}>
      {(provided, snapshot) => (
        // biome-ignore lint/a11y/useSemanticElements: dnd needs a div as the drag handle
        <div
          ref={provided.innerRef}
          {...provided.draggableProps}
          {...provided.dragHandleProps}
          role='button'
          tabIndex={0}
          aria-label={name}
          aria-describedby={cn(
            provided.dragHandleProps?.['aria-describedby'],
            popoverOpen && CARD_POPOVER_ID,
          )}
          onClick={() => set({ detailStudentId: id, hoverCard: null })}
          onKeyDown={onKeyDown}
          onMouseEnter={(event) => showPopover(event.currentTarget, HOVER_DELAY_MS)}
          onMouseLeave={hidePopover}
          onFocus={(event) =>
            event.target === event.currentTarget && showPopover(event.currentTarget, 0)
          }
          onBlur={hidePopover}
          className={cn(
            // border-border matches bg-muted in dark mode, so the hover edge mixes from the text color
            'cursor-grab rounded-md border border-transparent bg-background hover:border-foreground/25 focus-visible:outline-2 focus-visible:outline-blue-500',
            compact ? 'flex items-center gap-1.5 px-2 py-1' : 'flex flex-col gap-1.5 px-2 py-2',
            highlighted && 'ring-2 ring-blue-500',
            snapshot.isDragging && 'shadow-lg',
          )}
        >
          {compact ? (
            <>
              <LevelBadge level={student.level} />
              <span className='min-w-0 flex-1 truncate text-[13px]'>
                {prefix}
                {name}
              </span>
              {marks}
              {rank !== null && (
                <span className='text-[11px] tabular-nums text-muted-foreground'>#{rank}</span>
              )}
              {menu}
            </>
          ) : (
            <>
              <div className='flex items-center gap-2.5'>
                <div className='relative shrink-0'>
                  <ProfilePicture
                    firstName={student.firstName}
                    lastName={student.lastName}
                    studentId={student.studentId}
                    size='sm'
                  />
                  {student.nationality && (
                    <span
                      className='absolute -bottom-1 -left-2 rounded border bg-background px-0.5 text-[9px] leading-3'
                      title='Nationality'
                    >
                      {student.nationality}
                    </span>
                  )}
                </div>
                <div className='min-w-0 flex-1'>
                  <div className='flex min-w-0 items-center gap-1.5'>
                    <span className='min-w-0 flex-1 truncate text-sm leading-5'>
                      <GenderMark gender={student.gender} />
                      {prefix}
                      {name}
                    </span>
                    {marks}
                    <LevelBadge level={student.level} />
                    {menu}
                  </div>
                  {detailLine && (
                    <div className='truncate text-xs leading-4 text-muted-foreground'>
                      {detailLine}
                    </div>
                  )}
                </div>
              </div>
              {config.surveyEnabled && (
                <div
                  className='flex items-center gap-1 overflow-hidden rounded-full bg-muted p-0.5'
                  title={
                    teamId ? 'Preference rank of this project, then the top choices' : 'Top choices'
                  }
                >
                  {teamId && (
                    <span className='grid size-5 shrink-0 place-items-center rounded-full bg-primary text-[11px] text-primary-foreground'>
                      {rank ?? '-'}
                    </span>
                  )}
                  {topChoices.length ? (
                    topChoices.map((choice) => (
                      <span
                        key={choice.teamId}
                        className={cn(
                          'max-w-[7rem] truncate rounded-full px-1.5 text-[11px] leading-4',
                          choice.teamId === teamId
                            ? 'bg-blue-100 font-semibold text-blue-700 dark:bg-blue-950 dark:text-blue-300'
                            : 'bg-background text-muted-foreground',
                        )}
                      >
                        {teamById.get(choice.teamId)?.name ?? 'Unknown'}
                      </span>
                    ))
                  ) : (
                    <span className='px-1.5 text-[11px] text-muted-foreground'>
                      no survey answer
                    </span>
                  )}
                </div>
              )}
            </>
          )}
        </div>
      )}
    </Draggable>
  )
})
