import { Button, cn } from '@tumaet/prompt-ui-components'
import { AlertCircle, Check, Loader2 } from 'lucide-react'

export const AUTOSAVE_DELAY_MS = 600

export type SaveState =
  | { kind: 'idle' }
  | { kind: 'saving' }
  | { kind: 'saved' }
  | { kind: 'invalid'; message: string }
  | { kind: 'failed'; message: string }

interface SaveStatusProps {
  state: SaveState
  onRetry: () => void
}

// Docked at the bottom, so it stays visible on the long settings page
export const SaveStatus = ({ state, onRetry }: SaveStatusProps) => (
  <div
    role='status'
    className={cn(
      'fixed bottom-4 right-4 z-20 flex max-w-md items-center gap-2 rounded-full border bg-background px-4 py-2 text-sm shadow-md',
      state.kind === 'idle' && 'hidden',
      (state.kind === 'invalid' || state.kind === 'failed') &&
        'border-destructive text-destructive',
    )}
  >
    {state.kind === 'saving' && (
      <>
        <Loader2 className='h-4 w-4 animate-spin' />
        Saving...
      </>
    )}
    {state.kind === 'saved' && (
      <>
        <Check className='h-4 w-4 text-green-600' />
        All changes saved
      </>
    )}
    {state.kind === 'invalid' && (
      <>
        <AlertCircle className='h-4 w-4 shrink-0' />
        Not saved: {state.message}
      </>
    )}
    {state.kind === 'failed' && (
      <>
        <AlertCircle className='h-4 w-4 shrink-0' />
        {state.message}
        <Button size='sm' variant='outline' className='h-7' onClick={onRetry}>
          Retry
        </Button>
      </>
    )}
  </div>
)
