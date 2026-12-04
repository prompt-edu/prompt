import type { CoursePhaseParticipationWithStudent } from '@tumaet/prompt-shared-state'
import type { ExtraParticipantColumn } from '@tumaet/prompt-ui-components'
import type { SavedWaitlistEntry } from '../../../interfaces/waitlist'

export const createWaitlistColumn = (
  participations: CoursePhaseParticipationWithStudent[],
  waitlist: SavedWaitlistEntry[],
): ExtraParticipantColumn<number | null> => {
  const positionByParticipation = new Map(
    waitlist.map((entry) => [entry.courseParticipationId, entry.position]),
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
