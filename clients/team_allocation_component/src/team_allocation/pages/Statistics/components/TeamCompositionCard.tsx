import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  Input,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@tumaet/prompt-ui-components'
import { Users } from 'lucide-react'
import { useMemo, useState } from 'react'
import type { Workspace } from '../../../interfaces/matching'
import { StatisticsPanel } from '../../Matching/components/StatisticsPanel'
import type { TeamState } from '../../Matching/utils/board'
import { aggregate, metricOptions } from '../../Matching/utils/statistics'

interface TeamCompositionCardProps {
  workspace: Workspace
  teams: Map<string, TeamState>
}

export const TeamCompositionCard = ({ workspace, teams }: TeamCompositionCardProps) => {
  const [metricKey, setMetricKey] = useState('')
  const [search, setSearch] = useState('')
  const metrics = useMemo(() => metricOptions(workspace), [workspace])
  const metric = metrics.find((m) => m.key === metricKey) ?? metrics[0]
  const visible = useMemo(() => {
    const query = search.trim().toLowerCase()
    return [...teams.values()].filter((state) => state.team.name.toLowerCase().includes(query))
  }, [teams, search])
  const data = useMemo(() => metric && aggregate(metric, visible), [metric, visible])

  const empty = !teams.size
    ? 'There are no projects yet.'
    : !metric
      ? 'There are no attributes to compare yet.'
      : !visible.length
        ? 'No project matches the search.'
        : null

  return (
    <Card>
      <CardHeader className='flex flex-row flex-wrap items-start justify-between gap-4 space-y-0'>
        <div className='flex flex-col gap-1.5'>
          <CardTitle className='flex items-center gap-2'>
            <Users className='h-5 w-5' />
            Team Composition
          </CardTitle>
          <CardDescription>
            How the students placed in each project split up by the chosen attribute.
          </CardDescription>
        </div>
        {teams.size > 0 && metric && (
          <div className='flex flex-wrap gap-2'>
            <Input
              className='h-8 w-44'
              placeholder='Search projects'
              aria-label='Search projects'
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
            <Select value={metric.key} onValueChange={setMetricKey}>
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
          </div>
        )}
      </CardHeader>
      <CardContent>
        {empty || !metric || !data ? (
          <p className='py-6 text-center text-sm text-muted-foreground'>{empty}</p>
        ) : (
          <StatisticsPanel metric={metric} data={data} teams={teams} />
        )}
      </CardContent>
    </Card>
  )
}
