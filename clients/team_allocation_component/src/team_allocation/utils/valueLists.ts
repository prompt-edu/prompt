import type { Constraint } from '../interfaces/matching'

// The projects whose constraints name the list, "every project" for a constraint on all of them
export const listUsage = (
  listId: string,
  constraints: Constraint[],
  teamNameById: Map<string, string>,
): string[] => {
  const names = constraints
    .filter((c) => c.operator === 'inList' && c.value === listId)
    .flatMap((c) =>
      c.teamIds.length === 0
        ? ['every project']
        : c.teamIds.map((id) => teamNameById.get(id) ?? 'a deleted project'),
    )
  return [...new Set(names)].sort()
}
