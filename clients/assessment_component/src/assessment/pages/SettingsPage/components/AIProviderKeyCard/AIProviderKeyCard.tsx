import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  getPermissionString,
  Role,
  useAuthStore,
  useCourseStore,
} from '@tumaet/prompt-shared-state'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  Badge,
  Button,
  Card,
  Input,
  Label,
  useToast,
} from '@tumaet/prompt-ui-components'
import type { AxiosError } from 'axios'
import { format } from 'date-fns'
import { type FormEvent, useState } from 'react'
import { useParams } from 'react-router-dom'
import { assessmentApi } from '../../../../network/api'
import { assessmentCache } from '../../../../network/cache'
import { useGetAIProviderKeyStatus } from '../../../hooks/useGetAIProviderKeyStatus'

interface ErrorResponse {
  error?: string
}

// The server allows course lecturers and admins only; a PromptLecturer without a course role would
// get a 403, so the card is not shown to them.
const useCanManageAIProviderKey = (): boolean => {
  const { courseId } = useParams<{ courseId: string }>()
  const { permissions } = useAuthStore()
  const { courses } = useCourseStore()
  const course = courses.find((c) => c.id === courseId)

  return (
    permissions.includes(getPermissionString(Role.PROMPT_ADMIN)) ||
    permissions.includes(
      getPermissionString(Role.COURSE_LECTURER, course?.name, course?.semesterTag),
    )
  )
}

export const AIProviderKeyCard = () => {
  const { phaseId } = useParams<{ phaseId: string }>()
  const { toast } = useToast()
  const queryClient = useQueryClient()
  const canManage = useCanManageAIProviderKey()
  const { data: status, isPending, isError } = useGetAIProviderKeyStatus(canManage)

  const [key, setKey] = useState('')
  const [replacing, setReplacing] = useState(false)
  const [saveError, setSaveError] = useState<string | null>(null)
  const [removeDialogOpen, setRemoveDialogOpen] = useState(false)

  const setKeyMutation = useMutation({
    mutationFn: (providerKey: string) =>
      assessmentApi.aiProviderKey.set(phaseId ?? '', { key: providerKey }),
    onSuccess: () => {
      setKey('')
      setReplacing(false)
      setSaveError(null)
      toast({ title: 'Logos key saved' })
      assessmentCache.aiProviderKeyChanged(queryClient, phaseId)
    },
    onError: (error: AxiosError<ErrorResponse>) => {
      setSaveError(error.response?.data?.error ?? 'The key could not be saved. Please try again.')
    },
  })

  const removeKeyMutation = useMutation({
    mutationFn: () => assessmentApi.aiProviderKey.remove(phaseId ?? ''),
    onSuccess: () => {
      toast({ title: 'Logos key removed' })
      assessmentCache.aiProviderKeyChanged(queryClient, phaseId)
    },
    onError: () => {
      toast({
        title: 'Failed to remove the Logos key',
        description: 'Please try again later.',
        variant: 'destructive',
      })
    },
    onSettled: () => setRemoveDialogOpen(false),
  })

  if (!canManage) return null

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const trimmedKey = key.trim()
    if (!trimmedKey) return
    setKeyMutation.mutate(trimmedKey)
  }

  const cancelReplacing = () => {
    setKey('')
    setSaveError(null)
    setReplacing(false)
  }

  const configured = status?.configured ?? false
  const showForm = !configured || replacing

  return (
    <Card className='border-border shadow-sm'>
      <div className='space-y-6 p-6'>
        <div className='space-y-2'>
          <div className='flex items-center justify-between gap-2'>
            <h2 className='text-xl font-semibold text-foreground'>AI Features</h2>
            {status && (
              <Badge
                variant='outline'
                className={
                  configured
                    ? 'border-green-300 bg-green-100 text-green-800'
                    : 'border-border bg-muted text-muted-foreground'
                }
              >
                {configured ? 'Key Configured' : 'No Key'}
              </Badge>
            )}
          </div>
          <p className='max-w-3xl text-sm leading-6 text-muted-foreground'>
            AI features in this phase call the model through Logos with this phase&apos;s own key.
            Logos meters the usage per key, so entering the same key in several phases gives them a
            shared budget. Without a key, the phase shows no AI features.
          </p>
        </div>

        {isPending && <p className='text-sm text-muted-foreground'>Loading key status...</p>}
        {isError && (
          <p className='text-sm font-medium text-destructive' role='alert'>
            The key status could not be loaded.
          </p>
        )}

        {status && configured && !replacing && (
          <div className='flex flex-wrap items-center justify-between gap-4 rounded-md border border-border p-4'>
            <div className='space-y-1 text-sm'>
              <p className='font-medium text-foreground'>
                Logos key ending in <span className='font-mono'>{status.keySuffix}</span>
              </p>
              {status.setAt && (
                <p className='text-muted-foreground'>
                  Set by {status.setBy || 'an unknown user'} on{' '}
                  {format(new Date(status.setAt), 'dd.MM.yyyy HH:mm')}
                </p>
              )}
            </div>
            <div className='flex gap-2'>
              <Button variant='outline' onClick={() => setReplacing(true)}>
                Replace Key
              </Button>
              <Button variant='destructive' onClick={() => setRemoveDialogOpen(true)}>
                Remove Key
              </Button>
            </div>
          </div>
        )}

        {status && showForm && (
          <form className='space-y-2' onSubmit={handleSubmit}>
            <Label htmlFor='ai-provider-key'>{replacing ? 'New Logos Key' : 'Logos Key'}</Label>
            <div className='flex flex-wrap gap-2'>
              <Input
                id='ai-provider-key'
                type='password'
                autoComplete='off'
                className='max-w-md'
                placeholder='Paste the Logos key of this phase'
                value={key}
                onChange={(event) => setKey(event.target.value)}
                disabled={setKeyMutation.isPending}
              />
              <Button type='submit' disabled={!key.trim() || setKeyMutation.isPending}>
                {setKeyMutation.isPending ? 'Saving...' : 'Save Key'}
              </Button>
              {replacing && (
                <Button type='button' variant='ghost' onClick={cancelReplacing}>
                  Cancel
                </Button>
              )}
            </div>
            <p className='text-xs text-muted-foreground'>
              The key is stored encrypted and cannot be displayed again after saving.
            </p>
            {saveError && (
              <p className='text-sm font-medium text-destructive' role='alert'>
                {saveError}
              </p>
            )}
          </form>
        )}
      </div>

      <AlertDialog open={removeDialogOpen} onOpenChange={setRemoveDialogOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Remove the Logos Key?</AlertDialogTitle>
            <AlertDialogDescription>
              Without a key, the AI features of this phase are turned off until you enter a new one.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={removeKeyMutation.isPending}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => removeKeyMutation.mutate()}
              disabled={removeKeyMutation.isPending}
            >
              {removeKeyMutation.isPending ? 'Removing...' : 'Remove Key'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Card>
  )
}
