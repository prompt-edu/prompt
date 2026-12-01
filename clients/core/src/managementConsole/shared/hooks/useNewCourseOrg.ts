import type { OwnOrg } from '@core/interfaces/org'
import { useKeycloak } from '@core/keycloak/useKeycloak'
import { useOwnOrgs } from '@core/network/hooks/useOrgs'
import type { Course } from '@tumaet/prompt-shared-state'
import { isNewCourseOrgRequired } from '../utils/orgRoles'

export interface NewCourseOrg {
  orgs: OwnOrg[]
  required: boolean
  // The orgs of a required choice are still loading, or failed to load
  isLoading: boolean
  isError: boolean
  retry: () => void
}

/**
 * The orgs a new course can go into: the caller's own. Whether one is required follows from the
 * token's roles, not from the loaded orgs, so the form waits for them instead of going on without one.
 */
export const useNewCourseOrg = (source?: Course): NewCourseOrg => {
  const { getTokenPermissions } = useKeycloak()
  const { data: orgs = [], isPending, isError, refetch } = useOwnOrgs()
  const required = isNewCourseOrgRequired(getTokenPermissions(), source)
  return {
    orgs,
    required,
    isLoading: required && isPending,
    isError: required && isError,
    retry: () => void refetch(),
  }
}
