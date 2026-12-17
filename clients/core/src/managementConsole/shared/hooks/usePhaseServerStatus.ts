import { coreApi } from '@core/network/api'
import { coreKeys } from '@core/network/cache'
import { skipToken, useQuery } from '@tanstack/react-query'
import { useGetCoursePhaseTypes } from '../../pages/SystemStatusPage/hooks/useGetCoursePhaseTypes'
import {
  phaseServer,
  type ServiceStatus,
  serverProbeInterval,
  serverStatus,
} from '../../pages/SystemStatusPage/utils/phaseStatus'

/**
 * The status of the server behind a course phase type, from its SDK /info endpoint.
 * Undefined while it is checked, and for phase types that core handles itself.
 */
export function usePhaseServerStatus(coursePhaseType: string): ServiceStatus | undefined {
  const { data: phaseTypes = [] } = useGetCoursePhaseTypes()
  const server = phaseServer(phaseTypes, coursePhaseType)
  // Same key and options as the System Status page, so they share one probe per service.
  const probe = useQuery({
    queryKey: coreKeys.serviceInfo.ofService(server?.id ?? ''),
    queryFn: server ? () => coreApi.system.serviceInfo(server) : skipToken,
    retry: false,
    staleTime: 30_000,
    refetchInterval: (query) => serverProbeInterval(query.state.status, query.state.data),
  })
  return server && !probe.isPending ? serverStatus(probe) : undefined
}
