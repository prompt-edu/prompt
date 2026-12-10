import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@tumaet/prompt-ui-components'
import { Clock, Users, UserX } from 'lucide-react'
import type { MyPlacement } from '../../../interfaces/matching'

interface PlacementCardProps {
  placement: MyPlacement
}

export const PlacementCard = ({ placement }: PlacementCardProps) => {
  if (placement.status === 'team' && placement.team) {
    return (
      <Card>
        <CardHeader>
          <div className='flex items-center gap-2'>
            <Users className='h-5 w-5 text-primary' />
            <CardTitle>Your team: {placement.team.name}</CardTitle>
          </div>
          <CardDescription>The team allocation is published.</CardDescription>
        </CardHeader>
        <CardContent>
          <p className='text-sm font-medium mb-2'>Members</p>
          <ul className='grid gap-1 sm:grid-cols-2 text-sm'>
            {placement.team.members.map((member) => (
              <li key={`${member.firstName} ${member.lastName}`}>
                {member.firstName} {member.lastName}
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>
    )
  }

  if (placement.status === 'waitlist') {
    return (
      <Card>
        <CardHeader>
          <div className='flex items-center gap-2'>
            <Clock className='h-5 w-5 text-amber-600' />
            <CardTitle>You are on the waitlist</CardTitle>
          </div>
          <CardDescription>
            {placement.waitlistPosition !== null && placement.waitlistTotal !== null
              ? `Position ${placement.waitlistPosition} of ${placement.waitlistTotal}. `
              : ''}
            You get a team if a seat opens up. We will let you know.
          </CardDescription>
        </CardHeader>
      </Card>
    )
  }

  return (
    <Card>
      <CardHeader>
        <div className='flex items-center gap-2'>
          <UserX className='h-5 w-5 text-muted-foreground' />
          <CardTitle>You are not placed in a team</CardTitle>
        </div>
        <CardDescription>
          The team allocation is published, but you are not part of a team. Please contact your
          instructors if you think this is a mistake.
        </CardDescription>
      </CardHeader>
    </Card>
  )
}
