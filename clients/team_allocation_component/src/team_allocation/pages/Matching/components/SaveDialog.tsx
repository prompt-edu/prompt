import {
  Alert,
  AlertDescription,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  useToast,
} from '@tumaet/prompt-ui-components'
import { useSaveMatching } from '../../../network/matching/useMatching'
import { useMatchingData, useMatchingSettings } from '../MatchingContext'
import { useMatchingUiStore } from '../zustand/useMatchingUiStore'

export const Figures = ({ rows }: { rows: [string, number | string, string?][] }) => (
  <ul className='flex flex-col gap-1'>
    {rows.map(([label, value, hint]) => (
      <li key={label} className='flex items-center gap-2 rounded-md border px-2 py-1.5 text-sm'>
        <span className='flex-1'>
          {label}
          {hint && <small className='block text-xs text-muted-foreground'>{hint}</small>}
        </span>
        <b className='tabular-nums'>{value}</b>
      </li>
    ))}
  </ul>
)

export const SaveDialog = () => {
  const { workspace, model } = useMatchingData()
  const { phaseId, config } = useMatchingSettings()
  const set = useMatchingUiStore((s) => s.set)
  const save = useSaveMatching(phaseId)
  const { toast } = useToast()
  const { summary } = model
  const close = () => set({ dialog: null })

  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className='max-w-lg'>
        <DialogHeader>
          <DialogTitle>Save the draft</DialogTitle>
          <DialogDescription>
            Writes the draft to the allocation. Later phases and tutors see the teams, students do
            not until you publish.
          </DialogDescription>
        </DialogHeader>
        <Figures
          rows={[
            ['Changes not saved yet', workspace.unsavedChanges],
            ['Team assignments', summary.assigned],
            ...(config.waitlistAllowed
              ? [['Waitlist positions', summary.waitlisted] as [string, number]]
              : []),
            ['Without team', summary.unplaced],
          ]}
        />
        {summary.hardOpen > 0 && (
          <Alert variant='destructive'>
            <AlertDescription>
              {summary.hardOpen} hard constraints are not met. You can save anyway.
            </AlertDescription>
          </Alert>
        )}
        <DialogFooter className='gap-2'>
          <Button variant='outline' onClick={close}>
            Cancel
          </Button>
          <Button
            disabled={save.isPending}
            onClick={() =>
              save.mutate(undefined, {
                onSuccess: () => {
                  toast({ title: 'Saved. Later phases and tutors see the teams, students do not.' })
                  close()
                },
              })
            }
          >
            Save
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
