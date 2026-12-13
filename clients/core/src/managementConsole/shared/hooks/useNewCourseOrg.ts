import type { Org } from '@core/interfaces/org'
import { useKeycloak } from '@core/keycloak/useKeycloak'
import { useOrgs, useOwnOrgs } from '@core/network/hooks/useOrgs'
import { type Course, Role } from '@tumaet/prompt-shared-state'
import { courseOrgID, isNewCourseOrgRequired } from '../utils/orgRoles'

export interface NewCourseOrg {
  orgs: Org[]
  required: boolean
  // The source's org, when the caller may create the course there
  defaultOrgID?: string
  // The orgs of a required choice are still loading, or failed to load
  isLoading: boolean
  isError: boolean
  retry: () => void
}

/**
 * The orgs a new course can go into: every org for a PROMPT admin, the caller's own for anyone else.
 * Whether one is required follows from the token's roles, not from the loaded orgs, so the form waits
 * for them instead of going on without one. A copy starts in the source's org when that is among them.
 */
export const useNewCourseOrg = (source?: Course): NewCourseOrg => {
  const { getTokenPermissions } = useKeycloak()
  const tokenPermissions = getTokenPermissions()
  const isPromptAdmin = tokenPermissions.includes(Role.PROMPT_ADMIN)
  const allOrgs = useOrgs(isPromptAdmin)
  const ownOrgs = useOwnOrgs()
  const { data: orgs = [], isPending, isError, refetch } = isPromptAdmin ? allOrgs : ownOrgs
  const required = isNewCourseOrgRequired(tokenPermissions, source)
  const sourceOrgID = source && courseOrgID(source)
  return {
    orgs,
    required,
    defaultOrgID: orgs.some((org) => org.id === sourceOrgID) ? sourceOrgID : undefined,
    isLoading: required && isPending,
    isError: required && isError,
    retry: () => void refetch(),
  }
}
