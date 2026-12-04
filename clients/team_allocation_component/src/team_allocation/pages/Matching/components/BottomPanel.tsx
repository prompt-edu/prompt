import { Droppable } from '@hello-pangea/dnd'
import {
  Button,
  cn,
  Input,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@tumaet/prompt-ui-components'
import { useMemo, useState } from 'react'
import { useShallow } from 'zustand/react/shallow'
import { type CardView, POOL, WAITLIST } from '../hooks/useBoardModel'
import { useMatchingData, useMatchingSettings } from '../MatchingContext'
import { studentName } from '../utils/board'
import { aggregate, metricOptions } from '../utils/statistics'
import { type BottomTab, useMatchingUiStore } from '../zustand/useMatchingUiStore'
import { useVisibleTeams } from './ProjectBoard'
import { StatisticsPanel } from './StatisticsPanel'
import { StudentCard } from './StudentCard'

const PAGE_SIZE = 60

export const filterViews = (views: CardView[], query: string): CardView[] => {
  const q = query.trim().toLowerCase()
  return q ? views.filter((v) => studentName(v.student).toLowerCase().includes(q)) : views
}

const StudentList = ({ kind }: { kind: typeof POOL | typeof WAITLIST }) => {
  const { model } = useMatchingData()
  const { config } = useMatchingSettings()
  const poolSearch = useMatchingUiStore((s) => s.poolSearch)
  const [limit, setLimit] = useState(PAGE_SIZE)
  const views = filterViews(model.views.get(kind) ?? [], poolSearch)
  const waitlist = kind === WAITLIST
  const shown = views.slice(0, limit)

  return (
    <Droppable droppableId={kind} isDropDisabled={waitlist && !config.waitlistAllowed}>
      {(provided, snapshot) => (
        <div
          ref={provided.innerRef}
          {...provided.droppableProps}
          className={cn(
            'min-h-12 rounded-md',
            waitlist
              ? 'flex max-w-xl flex-col gap-1.5'
              : 'grid grid-cols-[repeat(auto-fill,minmax(230px,1fr))] gap-1.5',
            snapshot.isDraggingOver &&
              'outline-2 -outline-offset-2 outline-dashed outline-blue-500',
          )}
        >
          {shown.map((view, index) => (
            <StudentCard
              key={view.student.courseParticipationId}
              view={view}
              index={index}
              teamId={null}
              compact={waitlist}
              showPosition={waitlist}
            />
          ))}
          {provided.placeholder}
          {!views.length && !snapshot.isDraggingOver && (
            <p className='col-span-full py-3 text-center text-sm text-muted-foreground'>
              {poolSearch
                ? 'Nobody matches the search.'
                : waitlist
                  ? 'Nobody is on the waitlist.'
                  : 'Every student has a place.'}
            </p>
          )}
          {views.length > limit && (
            <div className='col-span-full'>
              <Button variant='outline' size='sm' onClick={() => setLimit(limit + PAGE_SIZE * 2)}>
                Show more ({views.length - limit} hidden)
              </Button>
            </div>
          )}
        </div>
      )}
    </Droppable>
  )
}

const Statistics = () => {
  const { workspace, model } = useMatchingData()
  const metricKey = useMatchingUiStore((s) => s.metric)
  const visible = useVisibleTeams()
  const metrics = useMemo(() => metricOptions(workspace), [workspace])
  const metric = metrics.find((m) => m.key === metricKey) ?? metrics[0]
  const data = useMemo(() => metric && aggregate(metric, visible), [metric, visible])
  if (!metric || !data) {
    return <p className='py-3 text-center text-sm text-muted-foreground'>No statistics yet.</p>
  }
  return <StatisticsPanel metric={metric} data={data} teams={model.teams} />
}

/** Students without a team, the waitlist and the statistics, docked below the projects. */
export const BottomPanel = () => {
  const { workspace, model } = useMatchingData()
  const { config } = useMatchingSettings()
  const { bottomTab, bottomOpen, poolSearch, metric, set } = useMatchingUiStore(
    useShallow((s) => ({
      bottomTab: s.bottomTab,
      bottomOpen: s.bottomOpen,
      poolSearch: s.poolSearch,
      metric: s.metric,
      set: s.set,
    })),
  )
  const metrics = useMemo(() => metricOptions(workspace), [workspace])
  const showWaitlist = config.waitlistAllowed || model.board.waitlist.length > 0
  const tab: BottomTab = bottomTab === 'waitlist' && !showWaitlist ? 'students' : bottomTab

  const tabButton = (key: BottomTab, label: string, detail?: string) => (
    <button
      type='button'
      aria-pressed={tab === key && bottomOpen}
      className={cn(
        'text-base font-bold',
        tab === key && bottomOpen ? 'text-foreground' : 'text-muted-foreground/70',
      )}
      onClick={() => set({ bottomTab: key, bottomOpen: true })}
    >
      {label}
      {detail && (
        <span className='ml-1.5 text-[11px] font-normal tabular-nums text-muted-foreground'>
          {detail}
        </span>
      )}
    </button>
  )

  return (
    <section
      aria-label='Students, waitlist and statistics'
      className='sticky bottom-0 z-10 mt-auto flex flex-col gap-2 rounded-t-lg border border-b-0 bg-card px-3 py-2.5 shadow-[0_-6px_16px_rgba(0,0,0,0.08)]'
    >
      <div className='flex flex-wrap items-center gap-x-3.5 gap-y-1'>
        {tabButton('students', 'Students', `${model.board.pool.length} without team`)}
        {showWaitlist && (
          <>
            <span className='text-border'>|</span>
            {tabButton('waitlist', 'Waitlist', `${model.board.waitlist.length}`)}
          </>
        )}
        <span className='text-border'>|</span>
        {tabButton('statistics', 'Statistics')}
        <span className='flex-1' />
        {bottomOpen &&
          (tab === 'statistics' ? (
            metrics.length > 0 && (
              <Select
                value={metric || metrics[0].key}
                onValueChange={(value) => set({ metric: value })}
              >
                <SelectTrigger className='h-8 w-48' aria-label='Statistic'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {metrics.map((m) => (
                    <SelectItem key={m.key} value={m.key}>
                      {m.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )
          ) : (
            <Input
              className='h-8 w-44'
              placeholder='Search'
              aria-label='Search students'
              value={poolSearch}
              onChange={(event) => set({ poolSearch: event.target.value })}
            />
          ))}
        <Button
          variant='outline'
          size='sm'
          aria-expanded={bottomOpen}
          onClick={() => set({ bottomOpen: !bottomOpen })}
        >
          {bottomOpen ? 'Hide' : 'Show'}
        </Button>
      </div>
      {bottomOpen && (
        <div className='max-h-[34vh] overflow-auto'>
          {tab === 'statistics' ? (
            <Statistics />
          ) : tab === 'waitlist' ? (
            <>
              {!config.waitlistAllowed && (
                <p className='mb-2 text-sm text-muted-foreground'>
                  The waitlist is off for this phase. Move these students to a project or the pool.
                </p>
              )}
              <StudentList key={WAITLIST} kind={WAITLIST} />
            </>
          ) : (
            <StudentList key={POOL} kind={POOL} />
          )}
        </div>
      )}
    </section>
  )
}
