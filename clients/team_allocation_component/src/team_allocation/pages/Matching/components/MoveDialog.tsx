import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  Dialog,
  DialogContent,
  DialogTitle,
} from '@tumaet/prompt-ui-components'
import { useMemo } from 'react'
import { type MoveTarget, useMatchingData, useMatchingSettings } from '../MatchingContext'
import {
  isExcluded,
  locationOf,
  studentName,
  suggestTeams,
  type TeamSuggestion,
} from '../utils/board'
import { useMatchingUiStore } from '../zustand/useMatchingUiStore'

export const suggestionDetail = (s: TeamSuggestion): string =>
  [
    `${s.size}${s.maxSize !== null ? ` / ${s.maxSize}` : ''}`,
    s.rank !== null && `choice #${s.rank}`,
    s.fills.length > 0 && `needs ${s.fills.join(', ')}`,
    s.full && 'full',
  ]
    .filter(Boolean)
    .join(' · ')

/** The keyboard alternative to drag and drop: pick a target, best suggestions first. */
export const MoveDialog = ({ studentId }: { studentId: string }) => {
  const { workspace, model } = useMatchingData()
  const { attributes, config, moveStudent } = useMatchingSettings()
  const set = useMatchingUiStore((s) => s.set)
  const student = model.board.studentById.get(studentId)
  const suggestions = useMemo(
    () => (student ? suggestTeams(student, model.teams, model.board, attributes) : []),
    [student, model, attributes],
  )
  if (!student) return null
  const location = locationOf(model.board, studentId)
  const close = () => set({ moveStudentId: null })
  const go = (target: MoveTarget) => {
    moveStudent(studentId, target)
    close()
  }

  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className='overflow-hidden p-0'>
        <DialogTitle className='sr-only'>Move {studentName(student)}</DialogTitle>
        <Command>
          <CommandInput placeholder={`Move ${studentName(student)} to...`} />
          <CommandList className='max-h-[60vh]'>
            <CommandEmpty>No project matches.</CommandEmpty>
            {suggestions.length > 0 && (
              <CommandGroup heading='Suggested'>
                {suggestions.map((s) => (
                  <CommandItem
                    key={s.team.id}
                    value={`suggested ${s.team.name} ${s.team.id}`}
                    onSelect={() => go({ kind: 'team', teamId: s.team.id })}
                  >
                    <span className='flex-1'>{s.team.name}</span>
                    <span className='text-xs text-muted-foreground'>{suggestionDetail(s)}</span>
                  </CommandItem>
                ))}
              </CommandGroup>
            )}
            <CommandGroup heading='All projects'>
              {workspace.teams
                .filter(
                  (t) =>
                    !(location.kind === 'team' && location.teamId === t.id) &&
                    !isExcluded(model.board, studentId, t.id),
                )
                .map((team) => (
                  <CommandItem
                    key={team.id}
                    value={`${team.name} ${team.id}`}
                    onSelect={() => go({ kind: 'team', teamId: team.id })}
                  >
                    {team.name}
                  </CommandItem>
                ))}
            </CommandGroup>
            <CommandGroup heading='Other'>
              {location.kind !== 'pool' && (
                <CommandItem value='without team pool' onSelect={() => go({ kind: 'pool' })}>
                  Without team
                </CommandItem>
              )}
              {config.waitlistAllowed && location.kind !== 'waitlist' && (
                <CommandItem value='waitlist' onSelect={() => go({ kind: 'waitlist' })}>
                  Waitlist
                </CommandItem>
              )}
            </CommandGroup>
          </CommandList>
        </Command>
      </DialogContent>
    </Dialog>
  )
}
