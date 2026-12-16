import { PhaseSidebarMapping } from '@managementConsole/PhaseMapping/PhaseSidebarMapping'
import { usePhaseServerStatus } from '@managementConsole/shared/hooks/usePhaseServerStatus'
import { Suspense } from 'react'
import { DisabledSidebarMenuItem } from './DisabledSidebarMenuItem'

interface PhaseSidebarItemProps {
  rootPath: string
  coursePhaseID: string
  title: string
  coursePhaseType: string
}

export const PhaseSidebarItem = ({
  rootPath,
  coursePhaseID,
  title,
  coursePhaseType,
}: PhaseSidebarItemProps) => {
  const serverStatus = usePhaseServerStatus(coursePhaseType)

  if (!(coursePhaseType in PhaseSidebarMapping)) {
    return <DisabledSidebarMenuItem title={`Unknown ${title}`} />
  }
  // A degraded server (e.g. its database is down) fails nearly every request, so it counts as down too.
  if (serverStatus === 'Offline' || serverStatus === 'OnlineUnhealthy') {
    return (
      <DisabledSidebarMenuItem
        title={title}
        warningMessage={`The ${title} service is currently unavailable`}
      />
    )
  }

  const PhaseComponent = PhaseSidebarMapping[coursePhaseType]
  return (
    <Suspense fallback={<DisabledSidebarMenuItem title={'Loading...'} />}>
      <PhaseComponent rootPath={rootPath} title={title} coursePhaseID={coursePhaseID} />
    </Suspense>
  )
}
