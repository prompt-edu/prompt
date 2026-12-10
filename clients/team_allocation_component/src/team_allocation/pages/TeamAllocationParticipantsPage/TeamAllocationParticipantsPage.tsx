import { useQuery } from '@tanstack/react-query'
import { useGetCoursePhaseParticipants } from '@tumaet/prompt-shared-state'
import {
  Alert,
  AlertDescription,
  AlertTitle,
  Button,
  CoursePhaseParticipationsTable,
  ErrorPage,
  type ExtraParticipantColumn,
  ManagementPageHeader,
  type ParticipantRow,
  PassStatusSummary,
  QueryGate,
  type TableFilter,
} from '@tumaet/prompt-ui-components'
import { AlertCircle } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useParams } from 'react-router-dom'
import type { Allocation } from '../../interfaces/allocation'
import type { MatchingStudent, Workspace } from '../../interfaces/matching'
import type { StudentName } from '../../interfaces/studentNameUpdateRequest'
import type { TeamWithSize } from '../../interfaces/team'
import type { SavedWaitlistEntry } from '../../interfaces/waitlist'
import { teamAllocationKeys } from '../../network/cache'
import { addStudentNamesToTeams } from '../../network/mutations/addStudentNamesToTeams'
import { getAllTeams } from '../../network/queries/getAllTeams'
import { getMatchingWorkspace } from '../../network/queries/getMatchingWorkspace'
import { getSavedWaitlist } from '../../network/queries/getSavedWaitlist'
import { getTeamAllocations } from '../../network/queries/getTeamAllocations'
import { SURVEY_STATUS_COLUMN_ID, SURVEY_STATUS_OPTIONS } from '../../utils/surveyStatus'
import { StudentDetailDialog } from './components/StudentDetailDialog'
import { createSurveyStatusColumn } from './components/SurveyStatusColumn'
import { createWaitlistColumn } from './components/WaitlistColumn'

export const TeamAllocationParticipantsPage = () => {
  const { phaseId } = useParams<{ phaseId: string }>()
  const [selectedStudent, setSelectedStudent] = useState<MatchingStudent | null>(null)

  const participationsQuery = useGetCoursePhaseParticipants()

  const teamsQuery = useQuery<TeamWithSize[]>({
    queryKey: teamAllocationKeys.teams(phaseId),
    queryFn: () => getAllTeams(phaseId ?? ''),
  })

  const teamAllocationsQuery = useQuery<Allocation[]>({
    queryKey: teamAllocationKeys.allocations(phaseId),
    queryFn: () => getTeamAllocations(phaseId ?? ''),
  })

  // One request for the survey status, answers and waitlist of every student
  const workspaceQuery = useQuery<Workspace>({
    queryKey: teamAllocationKeys.matching.workspace(phaseId),
    queryFn: () => getMatchingWorkspace(phaseId ?? ''),
  })

  const coursePhaseParticipations = participationsQuery.data
  const teams = teamsQuery.data
  const teamAllocations = teamAllocationsQuery.data
  // Undefined when the matching data could not be loaded: the table then has no Survey column.
  const workspace = workspaceQuery.data
  const showSurvey = workspace?.config.surveyEnabled ?? false
  const showWaitlist = workspace?.config.waitlistAllowed ?? false

  const waitlistQuery = useQuery<SavedWaitlistEntry[]>({
    queryKey: teamAllocationKeys.matching.waitlist(phaseId),
    queryFn: () => getSavedWaitlist(phaseId ?? ''),
    enabled: showWaitlist,
  })
  const waitlist = waitlistQuery.data

  const studentByParticipation = useMemo(
    () =>
      new Map(
        (workspace?.students ?? []).map((student) => [student.courseParticipationId, student]),
      ),
    [workspace],
  )

  const extraColumns = useMemo(() => {
    if (!teams || !teamAllocations) return []

    const teamNameById = new Map(teams.map(({ id, name }) => [id, name]))
    const teamNameByParticipation = new Map(
      teamAllocations.map(({ courseParticipationID, teamAllocation }) => [
        courseParticipationID,
        teamNameById.get(teamAllocation) ?? 'No Team',
      ]),
    )

    const teamNameExtraData =
      coursePhaseParticipations?.participations?.map((participation) => {
        const teamName =
          teamNameByParticipation.get(participation.courseParticipationID) ?? 'No Team'

        return {
          courseParticipationID: participation.courseParticipationID,
          value: teamName,
          stringValue: teamName,
        }
      }) ?? []

    const participations = coursePhaseParticipations?.participations ?? []
    return [
      {
        id: 'allocatedTeam',
        header: 'Allocated Team',

        accessorFn: (row) => teamNameByParticipation.get(row.courseParticipationID) ?? 'No Team',

        cell: ({ getValue }) => getValue(),

        enableSorting: true,
        sortingFn: (rowA, rowB) => {
          const a = rowA.getValue('allocatedTeam') as string
          const b = rowB.getValue('allocatedTeam') as string
          return a.localeCompare(b)
        },

        enableColumnFilter: true,
        filterFn: (row, columnId, filterValue) => {
          const value = String(row.getValue(columnId) ?? '').toLowerCase()
          if (!Array.isArray(filterValue)) return false
          return filterValue.map((v) => v.toLowerCase()).includes(value)
        },

        extraData: teamNameExtraData,
      } satisfies ExtraParticipantColumn<string>,
      ...(showWaitlist && waitlist ? [createWaitlistColumn(participations, waitlist)] : []),
      ...(showSurvey ? [createSurveyStatusColumn(participations, studentByParticipation)] : []),
    ]
  }, [
    coursePhaseParticipations?.participations,
    teams,
    teamAllocations,
    showSurvey,
    showWaitlist,
    waitlist,
    studentByParticipation,
  ])

  const extraFilters = useMemo<TableFilter<ParticipantRow>[]>(
    () =>
      showSurvey
        ? [
            {
              type: 'select',
              id: SURVEY_STATUS_COLUMN_ID,
              label: 'Survey',
              options: SURVEY_STATUS_OPTIONS,
            },
          ]
        : [],
    [showSurvey],
  )

  const openStudentDetail = (row: ParticipantRow) => {
    const student = studentByParticipation.get(row.courseParticipationID)
    if (student) setSelectedStudent(student)
  }

  useEffect(() => {
    if (!coursePhaseParticipations?.participations?.length || !phaseId) return

    const requestPayload = {
      studentNamesPerID: coursePhaseParticipations.participations.reduce(
        (acc, p) => {
          if (p.student?.firstName && p.student?.lastName) {
            acc[p.courseParticipationID] = {
              firstName: p.student.firstName,
              lastName: p.student.lastName,
            }
          }
          return acc
        },
        {} as Record<string, StudentName>,
      ),
    }

    void addStudentNamesToTeams(phaseId, requestPayload).catch((error) => {
      console.error('Failed to update student names:', error)
    })
  }, [coursePhaseParticipations, phaseId])

  if (!phaseId) return <ErrorPage description='Invalid course phase ID' />

  const renderTable = (retryMatchingData?: () => void) => (
    <div id='table-view' className='relative flex flex-col'>
      <ManagementPageHeader>Team Allocation Participants</ManagementPageHeader>
      <p className='text-sm text-muted-foreground mb-4'>
        This table shows all participants and their teams from the saved matching.
        {showSurvey && ' Click on a participant to see their survey answers.'}
      </p>
      {retryMatchingData && (
        <Alert variant='destructive' className='mb-4'>
          <AlertCircle className='h-4 w-4' />
          <AlertTitle>Could not fetch the matching data</AlertTitle>
          <AlertDescription className='flex flex-col items-start gap-2'>
            The survey status, the survey answers and the waitlist may be missing.
            <Button variant='outline' size='sm' onClick={retryMatchingData}>
              Retry
            </Button>
          </AlertDescription>
        </Alert>
      )}
      <div className='w-full'>
        <PassStatusSummary
          participations={coursePhaseParticipations?.participations ?? []}
          className='mb-4'
        />
        <CoursePhaseParticipationsTable
          phaseId={phaseId}
          participants={coursePhaseParticipations?.participations ?? []}
          extraColumns={extraColumns}
          extraFilters={extraFilters}
          onClickRowAction={workspace ? openStudentDetail : undefined}
        />
      </div>
      {workspace && (
        <StudentDetailDialog
          student={selectedStudent}
          workspace={workspace}
          open={selectedStudent !== null}
          onOpenChange={(open) => {
            if (!open) setSelectedStudent(null)
          }}
        />
      )}
    </div>
  )

  return (
    <QueryGate
      queries={[participationsQuery, teamsQuery, teamAllocationsQuery]}
      errorFallback={({ refetch }) => (
        <ErrorPage onRetry={refetch} description='Could not fetch participants or teams' />
      )}
    >
      <QueryGate
        queries={[workspaceQuery, waitlistQuery]}
        errorFallback={({ refetch }) => renderTable(refetch)}
      >
        {() => renderTable()}
      </QueryGate>
    </QueryGate>
  )
}
