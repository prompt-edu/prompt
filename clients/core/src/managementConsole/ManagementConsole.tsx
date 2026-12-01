import { AnnouncementBar } from '@core/announcementBanner/AnnouncementBar'
import { coreApi } from '@core/network/api'
import { coreKeys } from '@core/network/cache'
import { useOwnOrgs } from '@core/network/hooks/useOrgs'
import { Footer } from '@core/publicPages/shared/components/Footer'
import { useQuery } from '@tanstack/react-query'
import { type Course, useAuthStore, useCourseStore } from '@tumaet/prompt-shared-state'
import {
  DarkModeProvider,
  ErrorPage,
  LoadingPage,
  Separator,
  SidebarInset,
  SidebarProvider,
  SidebarTrigger,
  UnauthorizedPage,
} from '@tumaet/prompt-ui-components'
import React, { useEffect } from 'react'
import { useLocation, useNavigate, useParams } from 'react-router-dom'
import { RequireAuth } from '../keycloak/RequireAuth'
import { useKeycloak } from '../keycloak/useKeycloak'
import { Breadcrumbs } from './layout/Breadcrumbs/Breadcrumbs'
import { AppSidebar } from './layout/Sidebar/AppSidebar'
import { NavUserMenu } from './layout/Sidebar/CourseSwitchSidebar/components/NavUserMenu'
import CourseNotFound from './shared/components/CourseNotFound'
import { EmptyPage } from './shared/components/EmptyPage'
import { withOrgLecturerPermissions } from './shared/utils/orgRoles'

export const ManagementRoot = ({ children }: { children?: React.ReactNode }) => (
  <RequireAuth>
    <ManagementConsole>{children}</ManagementConsole>
  </RequireAuth>
)

const ManagementConsole = ({ children }: { children?: React.ReactNode }) => {
  const { logout, getTokenPermissions } = useKeycloak()
  const { user, permissions, setPermissions } = useAuthStore()
  const { courseId } = useParams<{ courseId: string }>()
  const hasChildren = React.Children.count(children) > 0
  const path = useLocation().pathname

  const {
    setCourses,
    setOwnCourseIDs,
    getSelectedCourseID,
    setSelectedCourseID,
    removeSelectedCourseID,
  } = useCourseStore()
  const navigate = useNavigate()

  // getting the courses
  const {
    data: fetchedCourses,
    isPending,
    isError: isCourseError,
    refetch: refetchCourses,
  } = useQuery<Course[]>({
    queryKey: coreKeys.courses.all(),
    queryFn: () => coreApi.courses.list(),
  })

  // getting the course ids of the course a user is enrolled in
  const {
    data: fetchedOwnCourseIDs,
    isPending: isOwnCourseIdPending,
    isError: isOwnCourseIdError,
    refetch: refetchOwnCourseIds,
  } = useQuery<string[]>({
    queryKey: coreKeys.courses.own(),
    queryFn: () => coreApi.courses.listOwnIDs(),
  })

  const refetch = () => {
    refetchOwnCourseIds()
    refetchCourses()
  }
  // An org Admin's Lecturer roles come with their orgs, so the course pages wait for them
  const { data: ownOrgs, isLoading: isOwnOrgsLoading } = useOwnOrgs()
  const isLoading = !user || isPending || isOwnCourseIdPending || isOwnOrgsLoading
  const isError = isCourseError || isOwnCourseIdError
  const courseExists = fetchedCourses?.some((course) => course.id === courseId)

  useEffect(() => {
    if (fetchedCourses) {
      // Spreading into a new array forces an immutable update.
      setCourses([...fetchedCourses])
    }
  }, [fetchedCourses, setCourses])

  // The token refresh replaces the permissions and a course may leave an org, so the org Admins'
  // Lecturer roles are derived anew from the token's own roles
  useEffect(() => {
    const effective = withOrgLecturerPermissions(
      getTokenPermissions(),
      fetchedCourses ?? [],
      ownOrgs ?? [],
    )
    if (
      effective.length !== permissions.length ||
      effective.some((permission) => !permissions.includes(permission))
    ) {
      setPermissions(effective)
    }
  }, [fetchedCourses, ownOrgs, permissions, getTokenPermissions, setPermissions])

  useEffect(() => {
    if (fetchedOwnCourseIDs) {
      setOwnCourseIDs([...fetchedOwnCourseIDs])
    }
  }, [fetchedOwnCourseIDs, setOwnCourseIDs])

  useEffect(() => {
    if (!fetchedCourses) return
    if (path === '/management') {
      const retrievedCourseID = getSelectedCourseID()
      const selectedCourse = fetchedCourses.find((course) => course.id === retrievedCourseID)
      if (retrievedCourseID && selectedCourse !== undefined) {
        navigate(`/management/course/${retrievedCourseID}`)
      } else if (fetchedCourses.length === 1) {
        // Single-course users should go straight to their course overview.
        navigate(`/management/course/${fetchedCourses[0].id}`)
      } else if (fetchedCourses.length > 1) {
        // Multi-course users should see the actual management landing page.
        navigate('/management/courses')
      } else {
        removeSelectedCourseID()
      }
    } else if (
      [
        '/management/courses',
        '/management/course-templates',
        '/management/course-archive',
      ].includes(path) ||
      (courseId && !courseExists)
    ) {
      removeSelectedCourseID()
    } else if (courseId && courseExists) {
      setSelectedCourseID(courseId)
    }
  }, [
    path,
    fetchedCourses,
    courseId,
    courseExists,
    navigate,
    getSelectedCourseID,
    removeSelectedCourseID,
    setSelectedCourseID,
  ])

  if (isError) {
    return <ErrorPage onRetry={() => refetch()} onLogout={() => logout()} />
  }

  if (isLoading) {
    return (
      <DarkModeProvider>
        <LoadingPage />
      </DarkModeProvider>
    )
  }

  // Check if the user has at least some Prompt rights
  if (permissions.length === 0 && fetchedCourses && fetchedCourses.length === 0) {
    return <UnauthorizedPage onLogout={logout} />
  }

  return (
    <DarkModeProvider>
      <AnnouncementBar />
      <SidebarProvider
        className='min-h-[calc(100svh-var(--announcement-bar-height,0px))] [&>.peer>div:first-child]:h-[calc(100svh-var(--announcement-bar-height,0px))]'
        style={
          {
            '--sidebar-width': 'calc(var(--sidebar-width-icon) + 222px + 1px)',
          } as React.CSSProperties
        }
      >
        <AppSidebar />
        <SidebarInset className='min-h-[calc(100svh-var(--announcement-bar-height,0px))]'>
          {courseId && !courseExists && <CourseNotFound courseId={courseId || ''} />}
          <header
            id='management-header'
            className='sticky top-0 z-10 md:top-[var(--announcement-bar-height,0px)] flex h-14 shrink-0 items-center justify-between gap-4 border-b bg-background px-4 print:hidden'
          >
            <div className='flex min-w-0 flex-1 items-center gap-2'>
              <SidebarTrigger className='-ml-1' />
              <Separator orientation='vertical' className='mr-2 h-4' />
              <Breadcrumbs />
            </div>
            <NavUserMenu onLogout={() => logout()} />
          </header>
          <div
            id='management-children'
            className='flex min-h-0 flex-1 flex-col gap-4 overflow-auto p-6 print:min-h-0 print:overflow-visible print:p-0'
          >
            {hasChildren ? children : <EmptyPage />}
          </div>
          <Footer />
        </SidebarInset>
      </SidebarProvider>
    </DarkModeProvider>
  )
}
