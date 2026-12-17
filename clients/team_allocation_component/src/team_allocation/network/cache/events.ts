import type { QueryClient } from '@tanstack/react-query'

import { teamAllocationKeys } from './keys'

type Id = string | undefined
type CacheKeys = readonly (readonly unknown[])[]

// A key holding `undefined` matches no cached entry, so invalidate from its last defined segment
const definedPrefixOf = (queryKey: readonly unknown[]): readonly unknown[] => {
  const missing = queryKey.indexOf(undefined)
  return missing === -1 ? queryKey : queryKey.slice(0, missing)
}

const invalidate = (queryClient: QueryClient, keys: CacheKeys): void => {
  for (const queryKey of keys) {
    queryClient.invalidateQueries({ queryKey: definedPrefixOf(queryKey) })
  }
}

const surveyContentKeys = (phaseId: Id): CacheKeys => [
  teamAllocationKeys.survey.form(phaseId),
  teamAllocationKeys.survey.statistics(phaseId),
  teamAllocationKeys.config(phaseId),
  teamAllocationKeys.matching.workspace(phaseId),
]

export const teamAllocationCache = {
  // Deleting a team cascades to its allocations, the survey preferences and the constraints for it,
  // and an import replaces the project constraints
  teamsChanged: (queryClient: QueryClient, phaseId: Id): void =>
    invalidate(queryClient, [
      teamAllocationKeys.teams(phaseId),
      teamAllocationKeys.allocations(phaseId),
      teamAllocationKeys.matching.constraints(phaseId),
      ...surveyContentKeys(phaseId),
    ]),

  // Every skill is a matching attribute
  skillsChanged: (queryClient: QueryClient, phaseId: Id): void =>
    invalidate(queryClient, [
      teamAllocationKeys.skills(phaseId),
      teamAllocationKeys.matching.attributes(phaseId),
      ...surveyContentKeys(phaseId),
    ]),

  surveyTimeframeChanged: (queryClient: QueryClient, phaseId: Id): void =>
    invalidate(queryClient, [
      teamAllocationKeys.survey.timeframe(phaseId),
      teamAllocationKeys.survey.form(phaseId),
      teamAllocationKeys.config(phaseId),
    ]),

  // Tutors are served as part of each team, and with their logins in the tutor list
  tutorsImported: (queryClient: QueryClient, phaseId: Id): void =>
    invalidate(queryClient, [
      teamAllocationKeys.teams(phaseId),
      teamAllocationKeys.tutors(phaseId),
    ]),

  mySurveyResponseSubmitted: (queryClient: QueryClient, phaseId: Id): void =>
    invalidate(queryClient, [teamAllocationKeys.survey.myResponse(phaseId)]),

  // The level source decides the level attribute, and the survey settings what the form asks
  matchingConfigChanged: (queryClient: QueryClient, phaseId: Id): void =>
    invalidate(queryClient, [
      teamAllocationKeys.matching.config(phaseId),
      teamAllocationKeys.matching.attributes(phaseId),
      ...surveyContentKeys(phaseId),
    ]),

  constraintsChanged: (queryClient: QueryClient, phaseId: Id): void =>
    invalidate(queryClient, [
      teamAllocationKeys.matching.constraints(phaseId),
      teamAllocationKeys.matching.workspace(phaseId),
    ]),

  // A list change reaches every constraint that names the list
  valueListsChanged: (queryClient: QueryClient, phaseId: Id): void =>
    invalidate(queryClient, [
      teamAllocationKeys.matching.valueLists(phaseId),
      teamAllocationKeys.matching.workspace(phaseId),
    ]),

  // Save writes the allocations later phases read
  matchingSaved: (queryClient: QueryClient, phaseId: Id): void =>
    invalidate(queryClient, [
      teamAllocationKeys.matching.workspace(phaseId),
      teamAllocationKeys.matching.publishPreview(phaseId),
      teamAllocationKeys.matching.waitlist(phaseId),
      teamAllocationKeys.allocations(phaseId),
    ]),

  // Publish sets the pass status of every placed student
  matchingPublished: (queryClient: QueryClient, phaseId: Id): void =>
    invalidate(queryClient, [
      teamAllocationKeys.matching.workspace(phaseId),
      teamAllocationKeys.matching.publishPreview(phaseId),
      teamAllocationKeys.matching.myPlacement(phaseId),
      teamAllocationKeys.participants(phaseId),
    ]),

  waitlistClosed: (queryClient: QueryClient, phaseId: Id): void =>
    invalidate(queryClient, [teamAllocationKeys.participants(phaseId)]),
}
