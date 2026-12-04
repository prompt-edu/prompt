import type { CoursePhaseParticipationWithStudent } from '@tumaet/prompt-shared-state'
import type { ExtraParticipantColumn } from '@tumaet/prompt-ui-components'
import type { Placement } from '../../../interfaces/matching'

export const createWaitlistColumn = (
  participations: CoursePhaseParticipationWithStudent[],
  placements: Placement[],
): ExtraParticipantColumn<number | null> => {
  const positionByParticipation = new Map(
    placements.map((p) => [p.courseParticipationId, p.waitlistPosition]),
  )
  const positionOf = (courseParticipationID: string) =>
    positionByParticipation.get(courseParticipationID) ?? null

  return {
    id: 'waitlistPosition',
    header: 'Waitlist',
    accessorFn: (row) => positionOf(row.courseParticipationID),
    cell: ({ getValue }) => {
      const position = getValue()
      return position !== null ? `#${position}` : null
    },
    enableSorting: true,
    extraData: participations.map(({ courseParticipationID }) => {
      const position = positionOf(courseParticipationID)
      return {
        courseParticipationID,
        value: position,
        stringValue: position !== null ? String(position) : '',
      }
    }),
  }
}
