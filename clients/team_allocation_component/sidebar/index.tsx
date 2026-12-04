import { LECTURER_ROLES, Role, type SidebarMenuItemProps } from '@tumaet/prompt-shared-state'
import { Users2 } from 'lucide-react'

// The sidebar is static data, so Survey Statistics stays listed when the survey is off; the page
// then says so
const sidebarItems: SidebarMenuItemProps = {
  title: 'Team Allocation',
  icon: <Users2 />,
  goToPath: '',
  requiredPermissions: [Role.PROMPT_ADMIN, Role.COURSE_LECTURER, Role.COURSE_STUDENT],
  subitems: [
    {
      title: 'Matching',
      goToPath: '/matching',
      requiredPermissions: LECTURER_ROLES,
    },
    {
      title: 'Participants',
      goToPath: '/participants',
      requiredPermissions: LECTURER_ROLES,
    },
    {
      title: 'Survey Statistics',
      goToPath: '/statistics',
      requiredPermissions: LECTURER_ROLES,
    },
    {
      title: 'Setup',
      goToPath: '/setup',
      requiredPermissions: LECTURER_ROLES,
    },
  ],
}

export default sidebarItems
