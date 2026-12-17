import { Card, CardContent, CardHeader, CardTitle, Progress } from '@tumaet/prompt-ui-components'
import { FolderKanban, ListChecks, UserCheck, UserX } from 'lucide-react'
import type { ReactNode } from 'react'
import { plural } from '../../../utils/plural'
import type { MatchingOverview } from '../utils/matchingOverview'

interface MatchingSummaryCardsProps {
  overview: MatchingOverview
  showWaitlist: boolean
}

const SummaryCard = ({
  title,
  icon,
  children,
}: {
  title: string
  icon: ReactNode
  children: ReactNode
}) => (
  <Card>
    <CardHeader className='flex flex-row items-center justify-between space-y-0 pb-2'>
      <CardTitle className='text-sm font-medium'>{title}</CardTitle>
      {icon}
    </CardHeader>
    <CardContent>{children}</CardContent>
  </Card>
)

export const MatchingSummaryCards = ({ overview, showWaitlist }: MatchingSummaryCardsProps) => {
  const { summary, teams, seats } = overview
  const placedShare = summary.students ? Math.round((100 * summary.assigned) / summary.students) : 0
  const withoutProject = summary.students - summary.assigned
  const open = summary.hardOpen + summary.softOpen

  return (
    <div className='grid gap-4 md:grid-cols-2 xl:grid-cols-4'>
      <SummaryCard
        title='Placed in a Project'
        icon={<UserCheck className='h-4 w-4 text-muted-foreground' />}
      >
        <div className='text-2xl font-bold'>
          {summary.assigned}
          <span className='text-sm font-normal text-muted-foreground'>
            {' '}
            / {plural(summary.students, 'student')}
          </span>
        </div>
        <Progress value={placedShare} className='mt-2 h-2' />
        <p className='text-xs text-muted-foreground mt-1'>{placedShare}% placed</p>
      </SummaryCard>

      <SummaryCard
        title='Without a Project'
        icon={<UserX className='h-4 w-4 text-muted-foreground' />}
      >
        <div className='text-2xl font-bold'>{withoutProject}</div>
        <p className='text-xs text-muted-foreground mt-1'>
          {withoutProject === 0
            ? 'Every student has a project'
            : showWaitlist
              ? `${summary.waitlisted} on the waitlist, ${summary.unplaced} without a place`
              : 'Still to place'}
        </p>
      </SummaryCard>

      <SummaryCard
        title='Projects'
        icon={<FolderKanban className='h-4 w-4 text-muted-foreground' />}
      >
        <div className='text-2xl font-bold'>{teams.size}</div>
        <p className='text-xs text-muted-foreground mt-1'>
          {teams.size === 0
            ? 'No projects yet'
            : seats === null
              ? 'Some projects have no size limit'
              : `${plural(seats, 'seat')}, ${Math.max(0, seats - summary.assigned)} free`}
        </p>
      </SummaryCard>

      <SummaryCard
        title='Constraints Met'
        icon={<ListChecks className='h-4 w-4 text-muted-foreground' />}
      >
        <div className='text-2xl font-bold'>
          {summary.rulesMet}
          <span className='text-sm font-normal text-muted-foreground'> / {summary.rulesTotal}</span>
        </div>
        <p className='text-xs text-muted-foreground mt-1'>
          {summary.rulesTotal === 0
            ? 'No constraints set'
            : open === 0
              ? 'All constraints met'
              : `${summary.hardOpen} hard and ${summary.softOpen} soft open`}
        </p>
      </SummaryCard>
    </div>
  )
}
