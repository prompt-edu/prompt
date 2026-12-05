import { ConstraintDialog } from '../../../components/ConstraintDialog'
import type { ConstraintInput } from '../../../interfaces/matching'
import { useSaveConstraint } from '../../../network/matching/useMatching'
import { plural } from '../../../utils/plural'
import { isNotFound } from '../../../utils/serverError'
import { useMatchingData, useMatchingSettings } from '../MatchingContext'
import {
  countsToward,
  isSatisfied,
  studentMatches,
  TEAM_SIZE_KEY,
  toRule,
} from '../utils/constraints'
import { useMatchingUiStore } from '../zustand/useMatchingUiStore'
import { toInput } from './ConstraintSummaryDialog'

/** Adds or edits a matching constraint, with live numbers from the current board. */
export const ConstraintBuilderDialog = ({
  teamId,
  constraintId,
}: {
  teamId?: string
  constraintId?: string
}) => {
  const { workspace, model } = useMatchingData()
  const { phaseId } = useMatchingSettings()
  const set = useMatchingUiStore((s) => s.set)
  const save = useSaveConstraint(phaseId)
  const existing = workspace.constraints.find((c) => c.id === constraintId)
  const back = () => set({ dialog: { type: 'constraints' } })

  const facts = (input: ConstraintInput) => {
    const rule = toRule(input, workspace.valueLists)
    const teamIds = input.teamIds.length ? input.teamIds : workspace.teams.map((t) => t.id)
    const states = teamIds.flatMap((id) => model.teams.get(id) ?? [])
    const met = states.filter((s) =>
      isSatisfied(rule, s.members.filter((m) => countsToward(m, rule)).length),
    ).length
    const matching = workspace.students.filter((s) => studentMatches(s, rule)).length
    return [
      input.attributeKey !== TEAM_SIZE_KEY &&
        `${matching} of ${plural(workspace.students.length, 'student')} match.`,
      `Met now in ${met} of ${plural(states.length, 'project')}.`,
    ]
      .filter(Boolean)
      .join(' ')
  }

  return (
    <ConstraintDialog
      valueLists={workspace.valueLists}
      initial={
        existing
          ? toInput(existing)
          : {
              teamIds: teamId ? [teamId] : [],
              attributeKey: '',
              operator: 'eq',
              value: '',
              values: [],
              min: 1,
              max: null,
              every: false,
              hard: false,
              weight: 50,
              origin: 'matching',
              active: true,
            }
      }
      isNew={!constraintId}
      attributes={workspace.attributes}
      teams={workspace.teams}
      isPending={save.isPending}
      facts={facts}
      // The id comes from the prop: a co-editor may have deleted the constraint in the meantime
      onSubmit={(input) =>
        save.mutate(
          { id: constraintId, input },
          { onSuccess: back, onError: (e) => isNotFound(e) && back() },
        )
      }
      onClose={back}
    />
  )
}
