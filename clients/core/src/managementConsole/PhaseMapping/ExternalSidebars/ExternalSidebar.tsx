import type { CourseParticipation } from '@core/managementConsole/shared/interfaces/CourseParticipation'
import { coreApi } from '@core/network/api'
import { coreKeys } from '@core/network/cache'
import { useQuery } from '@tanstack/react-query'
import {
  getPermissionString,
  Role,
  type SidebarMenuItemProps,
  useAuthStore,
  useCourseStore,
} from '@tumaet/prompt-shared-state'
import { ErrorPage } from '@tumaet/prompt-ui-components'
import { useParams } from 'react-router-dom'
import { DisabledSidebarMenuItem } from '../../layout/Sidebar/InsideSidebar/components/DisabledSidebarMenuItem'
import { InsideSidebarMenuItem } from '../../layout/Sidebar/InsideSidebar/components/InsideSidebarMenuItem'
import { usePhaseServerStatus } from '../../shared/hooks/usePhaseServerStatus'

interface ExternalSidebarProps {
  rootPath: string
  title?: string
  sidebarElement: SidebarMenuItemProps
  coursePhaseID?: string
}

export const ExternalSidebarComponent: React.FC<ExternalSidebarProps> = ({
  title,
  rootPath,
  sidebarElement,
  coursePhaseID,
}: ExternalSidebarProps) => {
  // Example of using a custom hook
  const { permissions } = useAuthStore() // Example of calling your custom hook
  const { courses, isStudentOfCourse } = useCourseStore()
  const courseId = useParams<{ courseId: string }>().courseId

  const course = courses.find((c) => c.id === courseId)
  const coursePhaseType = course?.coursePhases.find((p) => p.id === coursePhaseID)?.coursePhaseType
  const serverStatus = usePhaseServerStatus(coursePhaseType ?? '')

  // get the current progression if the user is a student
  const {
    data: fetchedCourseParticipation,
    isError: isCourseParticipationError,
    refetch: refetchCourseParticipation,
  } = useQuery<CourseParticipation>({
    queryKey: coreKeys.courses.myParticipation(courseId),
    queryFn: () => coreApi.courses.myParticipation(courseId ?? ''),
  })

  let hasComponentPermission = false
  if (sidebarElement.requiredPermissions && sidebarElement.requiredPermissions.length > 0) {
    // checks if user has access through keycloak roles
    hasComponentPermission = sidebarElement.requiredPermissions.some((role) => {
      return permissions.includes(getPermissionString(role, course?.name, course?.semesterTag))
    })

    // case that user is only student
    if (
      !hasComponentPermission &&
      coursePhaseID && // some sidebar items (i.e. Mailing are not connected to a phase)
      sidebarElement.requiredPermissions.includes(Role.COURSE_STUDENT) &&
      isStudentOfCourse(courseId ?? '') &&
      fetchedCourseParticipation
    ) {
      hasComponentPermission = fetchedCourseParticipation.activeCoursePhases.some(
        (phaseID) => phaseID === coursePhaseID,
      )
    }
  } else {
    // no permissions required
    hasComponentPermission = true
  }

  // we ignore this error if the user has access anyway
  if (isCourseParticipationError && !hasComponentPermission) {
    return (
      <ErrorPage
        message='Failed to get the course participation data'
        onRetry={refetchCourseParticipation}
      />
    )
  }

  // A degraded server (e.g. its database is down) fails nearly every request, so it counts as down too.
  // Checked after the permissions, so an outage does not reveal a phase the user cannot see.
  if (
    hasComponentPermission &&
    (serverStatus === 'Offline' || serverStatus === 'OnlineUnhealthy')
  ) {
    const phaseTitle = title || sidebarElement.title
    return (
      <DisabledSidebarMenuItem
        title={phaseTitle}
        warningMessage={`The ${phaseTitle} service is currently unavailable`}
      />
    )
  }

  return (
    <>
      {hasComponentPermission && (
        <InsideSidebarMenuItem
          title={title || sidebarElement.title}
          icon={sidebarElement.icon}
          goToPath={rootPath + sidebarElement.goToPath}
          subitems={
            sidebarElement.subitems
              ?.filter((subitem) => {
                const hasPermission = subitem.requiredPermissions?.some((role) => {
                  return permissions.includes(
                    getPermissionString(role, course?.name, course?.semesterTag),
                  )
                })
                if (subitem.requiredPermissions && !hasPermission) {
                  return false
                } else {
                  return true
                }
              })
              .map((subitem) => {
                return {
                  title: subitem.title,
                  goToPath: rootPath + subitem.goToPath,
                }
              }) || []
          }
        />
      )}
    </>
  )
}
