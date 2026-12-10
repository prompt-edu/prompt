import { useQuery } from '@tanstack/react-query'
import {
  type CoursePhaseParticipationsWithResolution,
  type CoursePhaseStudentIdentifierProps,
  getCoursePhaseParticipations,
  type Student,
  type Team,
} from '@tumaet/prompt-shared-state'
import { RenderStudents } from '@tumaet/prompt-ui-components'
import type React from 'react'
import { useMemo } from 'react'
import type { Allocation } from '../team_allocation/interfaces/allocation'
import { teamAllocationKeys } from '../team_allocation/network/cache'
import { getAllTeams } from '../team_allocation/network/queries/getAllTeams'
import { getTeamAllocations } from '../team_allocation/network/queries/getTeamAllocations'

export const StudentDetail: React.FC<CoursePhaseStudentIdentifierProps> = ({
  studentId: _studentId,
  coursePhaseId,
  courseId: _courseId,
  courseParticipationId,
}) => {
  const { data: teams, isPending: isTeamsPending } = useQuery<Team[]>({
    queryKey: teamAllocationKeys.teams(coursePhaseId),
    queryFn: () => getAllTeams(coursePhaseId),
  })

  const { data: coursePhaseParticipations, isPending: isParticipationsPending } =
    useQuery<CoursePhaseParticipationsWithResolution>({
      queryKey: teamAllocationKeys.participants(coursePhaseId),
      queryFn: () => getCoursePhaseParticipations(coursePhaseId),
    })

  const { data: teamAllocations, isPending: isAllocationsPending } = useQuery<Allocation[]>({
    queryKey: teamAllocationKeys.allocations(coursePhaseId),
    queryFn: () => getTeamAllocations(coursePhaseId),
  })

  const studentTeamInfo = useMemo(() => {
    if (!coursePhaseParticipations || !teamAllocations || !teams) {
      return null
    }

    // Use the passed courseParticipationId directly
    // Map course participation IDs to students
    const participationMap = new Map<string, Student>()
    coursePhaseParticipations.participations.forEach((p) => {
      participationMap.set(p.courseParticipationID, p.student)
    })

    // Find the allocation of this course participation ID
    const allocation = teamAllocations.find(
      (a) => a.courseParticipationID === courseParticipationId,
    )

    if (!allocation) {
      return null
    }

    // Find the team for this allocation
    const team = teams.find((t) => t.id === allocation.teamAllocation)

    if (!team) {
      return null
    }

    const members = teamAllocations
      .filter((a) => a.teamAllocation === team.id)
      .map((a) => participationMap.get(a.courseParticipationID))
      .filter(Boolean) as Student[]

    const tutors = team.tutors ?? []

    return { team, members, tutors }
  }, [coursePhaseParticipations, teamAllocations, teams, courseParticipationId])

  const isPending = isTeamsPending || isAllocationsPending || isParticipationsPending

  if (isPending) {
    return null
  }

  if (!studentTeamInfo) {
    return null
  }

  const { team, members, tutors } = studentTeamInfo

  return (
    <div className='text-sm'>
      <h4 className='font-semibold text-lg'>{team.name}</h4>

      <RenderStudents
        className='mb-2 mt-1'
        // The tutor import stores the student id as the tutor's id
        students={tutors.map((tutor) => ({
          id: tutor.id,
          firstName: tutor.firstName,
          lastName: tutor.lastName,
        }))}
        fallback={<p className='text-muted-foreground'>No tutors in this team</p>}
      />

      <RenderStudents
        students={members}
        fallback={<p className='text-muted-foreground'>No members in this team</p>}
      />
    </div>
  )
}
