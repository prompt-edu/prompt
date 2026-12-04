import { averageRank, type TeamState } from '../utils/board'
import type { Metric, MetricAggregate } from '../utils/statistics'

const MAX_TILES = 24
const RADIUS = 40
const CIRCUMFERENCE = 2 * Math.PI * RADIUS

const Donut = ({ metric, data }: { metric: Metric; data: MetricAggregate }) => {
  let offset = 0
  return (
    <svg viewBox='0 0 100 100' className='size-[150px]' role='img' aria-label={metric.label}>
      <title>{metric.label}</title>
      {data.totals.map((count, i) => {
        const length = data.total ? (CIRCUMFERENCE * count) / data.total : 0
        const arc = (
          <circle
            key={metric.segments[i].label}
            cx='50'
            cy='50'
            r={RADIUS}
            fill='none'
            stroke={metric.segments[i].color}
            strokeWidth='13'
            strokeDasharray={`${length} ${CIRCUMFERENCE - length}`}
            strokeDashoffset={-offset}
            transform='rotate(-90 50 50)'
          />
        )
        offset += length
        return arc
      })}
      <text x='50' y='50' textAnchor='middle' fontSize='16' fontWeight='700' fill='currentColor'>
        {data.total}
      </text>
      <text x='50' y='62' textAnchor='middle' fontSize='7' fill='currentColor'>
        assigned
      </text>
    </svg>
  )
}

export const StatisticsPanel = ({
  metric,
  data,
  teams,
}: {
  metric: Metric
  data: MetricAggregate
  teams: Map<string, TeamState>
}) => {
  const tiles = data.teams.slice(0, MAX_TILES)
  return (
    <div className='grid gap-3.5 md:grid-cols-[190px_minmax(0,1fr)]'>
      <div className='flex flex-col items-center gap-2'>
        <Donut metric={metric} data={data} />
        <ul className='flex w-full flex-col gap-0.5 text-xs'>
          {metric.segments.map((segment, i) => (
            <li key={segment.label} className='flex items-center gap-1.5'>
              <i className='size-2.5 shrink-0 rounded-full' style={{ background: segment.color }} />
              <span className='flex-1 truncate'>{segment.label}</span>
              <b className='tabular-nums'>{data.totals[i]}</b>
            </li>
          ))}
        </ul>
      </div>
      <div>
        <div className='grid grid-cols-[repeat(auto-fill,minmax(170px,1fr))] gap-1.5'>
          {tiles.map(({ team, memberSegments }) => {
            const rank =
              metric.key === 'preference'
                ? averageRank(teams.get(team.id)?.members ?? [], team.id)
                : null
            return (
              <div key={team.id} className='flex min-w-0 flex-col gap-1.5 rounded-md bg-muted p-2'>
                <div className='flex justify-between gap-1.5 text-[13px] font-bold'>
                  <span className='truncate'>{team.name}</span>
                  <span className='text-[11px] font-normal tabular-nums text-muted-foreground'>
                    {rank === null ? memberSegments.length : `avg #${rank.toFixed(1)}`}
                  </span>
                </div>
                <div className='flex flex-wrap gap-[3px]' aria-hidden>
                  {memberSegments.map((segment, i) => (
                    <span
                      key={i}
                      className='h-5 w-2 rounded-sm'
                      style={{ background: metric.segments[segment].color }}
                    />
                  ))}
                </div>
              </div>
            )
          })}
        </div>
        {data.teams.length > tiles.length && (
          <p className='mt-1.5 text-xs text-muted-foreground'>
            Showing {tiles.length} of {data.teams.length} projects. Use the project search to narrow
            down.
          </p>
        )}
      </div>
    </div>
  )
}
