import {
  Alert,
  AlertDescription,
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Label,
  Switch,
  useToast,
} from '@tumaet/prompt-ui-components'
import { Loader2 } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { apiErrorMessage } from '../../../network/matching/matchingApi'
import {
  useCloseWaitlist,
  usePublishMatching,
  usePublishPreview,
  useSaveMatching,
} from '../../../network/matching/useMatching'
import { plural } from '../../../utils/plural'
import { useMatchingData, useMatchingSettings } from '../MatchingContext'
import { nothingToPublish } from '../utils/status'
import { useMatchingUiStore } from '../zustand/useMatchingUiStore'
import { Figures } from './SaveDialog'

/** Publish the saved state to students, with the preview figures, the mail toggle and Close waitlist. */
export const PublishDialog = () => {
  const { workspace, model } = useMatchingData()
  const { phaseId, config } = useMatchingSettings()
  const set = useMatchingUiStore((s) => s.set)
  // Publishing sends the saved state, so unsaved edits are saved first and only then previewed
  const unsaved = workspace.unsavedChanges > 0
  const preview = usePublishPreview(phaseId, !unsaved)
  const save = useSaveMatching(phaseId)
  const publish = usePublishMatching(phaseId)
  const closeWaitlist = useCloseWaitlist(phaseId)
  const { toast } = useToast()
  const [sendMail, setSendMail] = useState(true)
  const [confirmClose, setConfirmClose] = useState(false)
  const close = () => set({ dialog: null })
  const data = preview.data
  const idle = !!data && nothingToPublish(workspace, data.mails, sendMail)

  const run = () =>
    publish.mutate(sendMail, {
      onSuccess: (result) => {
        toast({
          title: 'Published',
          description: `${plural(result.mailed, 'email')} sent${
            result.mailFailures
              ? `, ${result.mailFailures} failed. Check the course mailing settings, then publish again to resend them`
              : ''
          }. ${plural(result.passed, 'student')} passed this phase.`,
          variant: result.mailFailures ? 'destructive' : undefined,
        })
        close()
      },
    })

  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className='max-h-[90vh] max-w-lg overflow-auto'>
        <DialogHeader>
          <DialogTitle>
            {data && !data.firstPublish ? 'Publish changes to students' : 'Publish to students'}
          </DialogTitle>
          <DialogDescription>
            {data && !data.firstPublish
              ? `Students still see the last published state. Only students whose placement changed get the email "${config.changeMail.subject}".`
              : `Students see ${config.waitlistAllowed ? 'their team or their waitlist position' : 'their team'} in PROMPT and get an email. Students may read it right away, so this cannot be taken back quietly.`}
          </DialogDescription>
        </DialogHeader>

        {unsaved ? (
          <Alert>
            <AlertDescription>
              {plural(workspace.unsavedChanges, 'change')} not saved yet. Students get the saved
              state, so save the changes first to see what publishing does.
            </AlertDescription>
          </Alert>
        ) : preview.isPending ? (
          <Loader2 className='mx-auto size-5 animate-spin' aria-label='Loading the preview' />
        ) : preview.isError || !data ? (
          <p className='text-sm text-red-600'>{apiErrorMessage(preview.error)}</p>
        ) : (
          <>
            <Figures
              rows={[
                ['Newly placed', data.newlyPlaced],
                ['Changed team', data.changedTeam],
                ['Removed from a team', data.removed],
                ...(config.waitlistAllowed
                  ? [['On the waitlist', data.waitlisted] as [string, number]]
                  : []),
                ['Unchanged', data.unchanged],
                ['Without team', data.unplaced, 'They get no email.'],
              ]}
            />
            {data.removedButPassed.length > 0 && (
              <Alert variant='destructive'>
                <AlertDescription>
                  {plural(data.removedButPassed.length, 'student')} left their team but already
                  passed this phase. Their pass status stays as it is. Check them in{' '}
                  <Link to='../participants' relative='path' className='underline'>
                    Participants
                  </Link>
                  .
                </AlertDescription>
              </Alert>
            )}
            {model.summary.hardOpen > 0 && (
              <Alert variant='destructive'>
                <AlertDescription>
                  {plural(model.summary.hardOpen, 'hard constraint')} not met.
                </AlertDescription>
              </Alert>
            )}
          </>
        )}

        <div className='flex items-center justify-between gap-3'>
          <Label htmlFor='publish-send-mail'>
            Send emails
            <small className='block text-xs font-normal text-muted-foreground'>
              {data && !unsaved ? `${plural(data.mails, 'email')} to send. ` : ''}Templates are
              edited in Setup.
            </small>
          </Label>
          <Switch id='publish-send-mail' checked={sendMail} onCheckedChange={setSendMail} />
        </div>

        <DialogFooter className='gap-2 sm:justify-between'>
          {config.waitlistAllowed && workspace.published ? (
            <Button variant='outline' onClick={() => setConfirmClose(true)}>
              Close waitlist...
            </Button>
          ) : (
            <span />
          )}
          <div className='flex gap-2'>
            <Button variant='outline' onClick={close}>
              Cancel
            </Button>
            {unsaved ? (
              <Button disabled={save.isPending} onClick={() => save.mutate(undefined)}>
                Save changes
              </Button>
            ) : (
              <Button
                disabled={publish.isPending || !data || preview.isFetching || idle}
                title={idle ? 'Nothing changed and no email is due' : undefined}
                onClick={run}
              >
                Publish
              </Button>
            )}
          </div>
        </DialogFooter>
      </DialogContent>

      <AlertDialog open={confirmClose} onOpenChange={setConfirmClose}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Close the waitlist?</AlertDialogTitle>
            <AlertDialogDescription>
              Every student on the saved waitlist gets the pass status "failed" and can no longer
              move up. This cannot be undone here.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() =>
                closeWaitlist.mutate(undefined, {
                  onSuccess: (result) =>
                    toast({
                      title: `Waitlist closed. ${plural(result.failed, 'student')} set to failed.`,
                    }),
                })
              }
            >
              Close waitlist
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Dialog>
  )
}
