import { type ExtendedRouteObject, LECTURER_ROLES, Role } from '@tumaet/prompt-shared-state'
import { Navigate, useParams } from 'react-router-dom'
import { MatchingPage } from '../src/team_allocation/pages/Matching/MatchingPage'
import { SettingsPage } from '../src/team_allocation/pages/Settings/SettingsPage'
import { StatisticsPage } from '../src/team_allocation/pages/Statistics/StatisticsPage'
import { StudentSurveyPage } from '../src/team_allocation/pages/StudentSurvey/StudentSurveyPage'
import { TeamAllocationParticipantsPage } from '../src/team_allocation/pages/TeamAllocationParticipantsPage/TeamAllocationParticipantsPage'

// Allocations became Matching, so old links keep working
const RedirectTo = ({ page }: { page: string }) => {
  const { courseId, phaseId } = useParams<{ courseId: string; phaseId: string }>()
  return <Navigate to={`/management/course/${courseId}/${phaseId}/${page}`} replace />
}

const routes: ExtendedRouteObject[] = [
  {
    path: '',
    element: <StudentSurveyPage />,
    requiredPermissions: [Role.PROMPT_ADMIN, Role.COURSE_LECTURER, Role.COURSE_STUDENT],
  },
  {
    path: '/participants',
    element: <TeamAllocationParticipantsPage />,
    requiredPermissions: LECTURER_ROLES,
  },
  {
    path: '/matching',
    element: <MatchingPage />,
    requiredPermissions: LECTURER_ROLES,
  },
  {
    path: '/allocations',
    element: <RedirectTo page='matching' />,
    requiredPermissions: LECTURER_ROLES,
  },
  {
    path: '/statistics',
    element: <StatisticsPage />,
    requiredPermissions: LECTURER_ROLES,
  },
  {
    path: '/settings',
    element: <SettingsPage />,
    requiredPermissions: LECTURER_ROLES,
  },
]

export default routes
