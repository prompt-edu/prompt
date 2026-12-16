import { AISidebar } from '@managementConsole/PhaseMapping/ExternalSidebars/AISidebar'
import { CourseAuditLogSidebar } from '@managementConsole/PhaseMapping/ExternalSidebars/CourseAuditLogSidebar'
import { CourseConfiguratorSidebar } from '@managementConsole/PhaseMapping/ExternalSidebars/CourseConfiguratorSidebar'
import { CourseMailingSidebar } from '@managementConsole/PhaseMapping/ExternalSidebars/CourseMailingSidebar'
import { CourseSettingsSidebar } from '@managementConsole/PhaseMapping/ExternalSidebars/CourseSettingsSidebar'
import { CourseUserManagementSidebar } from '@managementConsole/PhaseMapping/ExternalSidebars/CourseUserManagementSidebar'
import { useCourseStore } from '@tumaet/prompt-shared-state'
import {
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarMenu,
} from '@tumaet/prompt-ui-components'
import { Gauge } from 'lucide-react'
import { useMemo } from 'react'
import { useParams } from 'react-router-dom'
import { InsideSidebarMenuItem } from './components/InsideSidebarMenuItem'
import { PhaseSidebarItem } from './components/PhaseSidebarItem'

export const InsideCourseSidebar = () => {
  const { courseId } = useParams<{ courseId: string }>()
  const { courses } = useCourseStore()

  const rootPath = `/management/course/${courseId}`

  const { sortedPhases } = useMemo(() => {
    const activeCourse = courses.find((c) => c.id === courseId)
    const phasesSorted =
      activeCourse?.coursePhases
        .filter((phase) => phase.sequenceOrder !== -1) // filter out the ones without sequence order
        .sort((a, b) => a.sequenceOrder - b.sequenceOrder) || []
    return { sortedPhases: phasesSorted }
  }, [courseId, courses])

  return (
    <SidebarMenu>
      <SidebarGroup className='pb-0'>
        <SidebarGroupContent>
          <InsideSidebarMenuItem goToPath={rootPath} icon={<Gauge />} title='Overview' />
          <CourseConfiguratorSidebar rootPath={rootPath} title='Course Configurator' />
          <CourseSettingsSidebar rootPath={rootPath} title='Settings' />
          <CourseUserManagementSidebar rootPath={rootPath} title='User Management' />
          <CourseMailingSidebar rootPath={rootPath} title='Mailing' />
          <CourseAuditLogSidebar rootPath={rootPath} title='Audit Log' />
          <AISidebar rootPath={rootPath} title='AI Calls' />
        </SidebarGroupContent>
      </SidebarGroup>

      {/* Keep more room above the label than below it, so it reads as heading the phases. */}
      <SidebarGroup className='pt-1'>
        <SidebarGroupLabel>Course Phases</SidebarGroupLabel>
        <SidebarGroupContent>
          {sortedPhases.map((phase) => (
            <PhaseSidebarItem
              key={phase.id}
              rootPath={`${rootPath}/${phase.id}`}
              coursePhaseID={phase.id}
              title={phase.name}
              coursePhaseType={phase.coursePhaseType}
            />
          ))}

          {/*
            Empty state shown when no phase menu item is visible to the current user.
            This covers a course with no phases and a course whose phases are all
            hidden by permissions (e.g. a student whose phases have no student-facing
            sidebar). The sibling selector hides this block as soon as any real phase
            menu item renders above it, so we rely on what is actually rendered rather
            than re-deriving per-phase visibility (which depends on async participation
            data and remote sidebar configs).
          */}
          <p className='px-2 text-xs text-muted-foreground [[data-sidebar=menu-item]~&]:hidden'>
            No course phases yet.
          </p>
        </SidebarGroupContent>
      </SidebarGroup>
    </SidebarMenu>
  )
}
