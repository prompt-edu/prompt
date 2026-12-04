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
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from '@tumaet/prompt-ui-components'
import { ChevronDown, ChevronUp, Maximize2, Minimize2, Search } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useShallow } from 'zustand/react/shallow'
import { type CardView, POOL, WAITLIST } from '../hooks/useBoardModel'
import { useMatchingData, useMatchingSettings } from '../MatchingContext'
import { type PoolSort, sortViews, studentName } from '../utils/board'
import { aggregate, metricOptions } from '../utils/statistics'
import { type BottomTab, useMatchingUiStore } from '../zustand/useMatchingUiStore'
import { useVisibleTeams } from './ProjectBoard'
import { StatisticsPanel } from './StatisticsPanel'
import { StudentCard } from './StudentCard'

const PAGE_SIZE = 60

const SORT_LABELS: Record<PoolSort, string> = {
  name: 'Name A-Z',
  level: 'Level, highest first',
  survey: 'No survey answer first',
}

export const filterViews = (views: CardView[], query: string): CardView[] => {
  const q = query.trim().toLowerCase()
  return q ? views.filter((v) => studentName(v.student).toLowerCase().includes(q)) : views
}

const StudentList = ({
  kind,
  views,
}: {
  kind: typeof POOL | typeof WAITLIST
  /** Already searched and sorted. */
  views: CardView[]
}) => {
  const { config } = useMatchingSettings()
  const density = useMatchingUiStore((s) => s.density)
  const poolSearch = useMatchingUiStore((s) => s.poolSearch)
  const set = useMatchingUiStore((s) => s.set)
  const [limit, setLimit] = useState(PAGE_SIZE)
  const waitlist = kind === WAITLIST
  const compact = waitlist || density === 'compact'
  const shown = views.slice(0, limit)

  return (
    <Droppable droppableId={kind} isDropDisabled={waitlist && !config.waitlistAllowed}>
      {(provided, snapshot) => (
        // bg-muted with bg-background cards, like the project columns, so cards keep an edge in both themes
        <div
          ref={provided.innerRef}
          {...provided.droppableProps}
          className={cn(
            'min-h-14 rounded-lg bg-muted p-2 transition-colors',
            waitlist
              ? 'flex max-w-2xl flex-col gap-1.5'
              : cn(
                  'grid gap-1.5',
                  compact
                    ? 'grid-cols-[repeat(auto-fill,minmax(200px,1fr))]'
                    : 'grid-cols-[repeat(auto-fill,minmax(240px,1fr))]',
                ),
            snapshot.isDraggingOver &&
              'bg-blue-50 outline-2 -outline-offset-2 outline-dashed outline-blue-500 dark:bg-blue-950',
          )}
        >
          {shown.map((view, index) => (
            <StudentCard
              key={view.student.courseParticipationId}
              view={view}
              index={index}
              teamId={null}
              compact={compact}
              showPosition={waitlist}
            />
          ))}
          {provided.placeholder}
          {!views.length && (
            <div className='col-span-full flex flex-col items-center gap-2 py-3 text-center text-sm text-foreground/70'>
              {snapshot.isDraggingOver ? (
                <p>{waitlist ? 'Drop to add to the waitlist.' : 'Drop to leave without a team.'}</p>
              ) : poolSearch ? (
                <>
                  <p>Nobody matches "{poolSearch.trim()}".</p>
                  <Button variant='outline' size='sm' onClick={() => set({ poolSearch: '' })}>
                    Clear search
                  </Button>
                </>
              ) : (
                <p>{waitlist ? 'Nobody is on the waitlist.' : 'Every student has a place.'}</p>
              )}
            </div>
          )}
          {views.length > limit && (
            <div className='col-span-full flex justify-center pt-1'>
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
  const { bottomTab, bottomOpen, bottomTall, poolSearch, poolSort, metric, set } =
    useMatchingUiStore(
      useShallow((s) => ({
        bottomTab: s.bottomTab,
        bottomOpen: s.bottomOpen,
        bottomTall: s.bottomTall,
        poolSearch: s.poolSearch,
        poolSort: s.poolSort,
        metric: s.metric,
        set: s.set,
      })),
    )
  const metrics = useMemo(() => metricOptions(workspace), [workspace])
  const showWaitlist = config.waitlistAllowed || model.board.waitlist.length > 0
  const tab: BottomTab = bottomTab === 'waitlist' && !showWaitlist ? 'students' : bottomTab

  const sorts: PoolSort[] = ['name']
  if (config.levelSource !== 'none') sorts.push('level')
  if (config.surveyEnabled) sorts.push('survey')
  const sort = sorts.includes(poolSort) ? poolSort : 'name'

  const kind = tab === 'waitlist' ? WAITLIST : POOL
  const all = model.views.get(kind) ?? []
  // The waitlist keeps its order: a drop there lands between the visible neighbors
  const views = useMemo(() => {
    const found = filterViews(all, poolSearch)
    return kind === POOL ? sortViews(found, sort) : found
  }, [all, poolSearch, kind, sort])

  const tabTrigger = (key: BottomTab, label: string, count?: number, countLabel?: string) => (
    <TabsTrigger
      value={key}
      className='group gap-1.5 py-1'
      onClick={() => set({ bottomOpen: true })}
    >
      {label}
      {count !== undefined && (
        <>
          {' '}
          <span className='rounded-full bg-background px-1.5 text-[11px] leading-[18px] tabular-nums group-data-[state=active]:bg-muted'>
            {count}
            <span className='sr-only'> {countLabel}</span>
          </span>
        </>
      )}
    </TabsTrigger>
  )

  const listTools = (
    <>
      <span role='status' className='text-xs tabular-nums text-muted-foreground'>
        {poolSearch.trim() && `${views.length} of ${all.length}`}
      </span>
      <div className='relative'>
        <Search
          className='pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground'
          aria-hidden
        />
        <Input
          type='search'
          className='h-9 w-56 pl-8'
          placeholder='Search by name'
          aria-label='Search students'
          value={poolSearch}
          onChange={(event) => set({ poolSearch: event.target.value })}
        />
      </div>
      {tab === 'students' && sorts.length > 1 && (
        <Select value={sort} onValueChange={(value) => set({ poolSort: value as PoolSort })}>
          <SelectTrigger className='h-9 w-52' aria-label='Sort students'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {sorts.map((key) => (
              <SelectItem key={key} value={key}>
                {SORT_LABELS[key]}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
    </>
  )

  const metricSelect = metrics.length > 0 && (
    <Select value={metric || metrics[0].key} onValueChange={(value) => set({ metric: value })}>
      <SelectTrigger className='h-9 w-52' aria-label='Statistic'>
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

  return (
    <section
      aria-label='Students, waitlist and statistics'
      className='sticky bottom-0 z-10 mt-auto rounded-t-lg border border-b-0 bg-card px-3 py-2.5 shadow-[0_-6px_16px_rgba(0,0,0,0.08)]'
    >
      <Tabs
        value={tab}
        onValueChange={(value) => set({ bottomTab: value as BottomTab, bottomOpen: true })}
        className='flex flex-col gap-2'
      >
        <div className='flex flex-wrap items-center gap-2'>
          <TabsList className='h-9'>
            {tabTrigger('students', 'Students', model.board.pool.length, 'without team')}
            {showWaitlist &&
              tabTrigger('waitlist', 'Waitlist', model.board.waitlist.length, 'on the waitlist')}
            {tabTrigger('statistics', 'Statistics')}
          </TabsList>
          <span className='flex-1' />
          {bottomOpen && (tab === 'statistics' ? metricSelect : listTools)}
          {bottomOpen && (
            <Button
              variant='ghost'
              size='icon'
              className='size-9'
              aria-label='Expand panel'
              aria-pressed={bottomTall}
              title={bottomTall ? 'Shrink panel' : 'Expand panel'}
              onClick={() => set({ bottomTall: !bottomTall })}
            >
              {bottomTall ? <Minimize2 /> : <Maximize2 />}
            </Button>
          )}
          <Button
            variant='outline'
            size='sm'
            aria-expanded={bottomOpen}
            onClick={() => set({ bottomOpen: !bottomOpen })}
          >
            {bottomOpen ? <ChevronDown /> : <ChevronUp />}
            {bottomOpen ? 'Hide' : 'Show'}
          </Button>
        </div>
        {bottomOpen && (
          <TabsContent
            value={tab}
            className={cn('mt-0 overflow-auto', bottomTall ? 'max-h-[65vh]' : 'max-h-[38vh]')}
          >
            {tab === 'statistics' ? (
              <Statistics />
            ) : (
              <>
                {tab === 'waitlist' && !config.waitlistAllowed && (
                  <p className='mb-2 text-sm text-muted-foreground'>
                    The waitlist is off for this phase. Move these students to a project or the
                    pool.
                  </p>
                )}
                <StudentList key={kind} kind={kind} views={views} />
              </>
            )}
          </TabsContent>
        )}
      </Tabs>
    </section>
  )
}
