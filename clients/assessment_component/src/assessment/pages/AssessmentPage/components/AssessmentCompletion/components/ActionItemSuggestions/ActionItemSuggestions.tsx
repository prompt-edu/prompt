import { useMutation } from '@tanstack/react-query'
import {
  Badge,
  Button,
  Textarea,
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@tumaet/prompt-ui-components'
import { isAxiosError } from 'axios'
import { AlertCircle, Check, Loader2, Sparkles, X } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useParams } from 'react-router-dom'

import type { SuggestionEvent } from '../../../../../../interfaces/actionItemSuggestion'
import type { FeedbackItem } from '../../../../../../interfaces/feedbackItem'
import { assessmentApi } from '../../../../../../network/api'
import { useGetFeedbackItemsForStudent } from '../../../FeedbackItemsPanel/hooks/useGetFeedbackItemsForStudent'
import {
  citationTargets,
  editDistance,
  errorBodyMessage,
  parseSuggestions,
  readChatStream,
  type Suggestion,
} from './utils'

interface ActionItemSuggestionsProps {
  courseParticipationID: string
  // Adds the reviewer's text as a new action item.
  onAdd: (action: string) => Promise<void>
}

interface SuggestionDraft extends Suggestion {
  key: string
  draft: string
  // The audit call of the stream the suggestion came from.
  callId?: string
}

interface SuggestionEventRequest {
  callId?: string
  event: SuggestionEvent
}

// Real suggestions run over several lines, so each field grows to show its whole text.
const growToContent = (element: HTMLTextAreaElement | null) => {
  if (!element) return
  element.style.height = 'auto'
  // The height includes the border, which scrollHeight leaves out.
  const border = element.offsetHeight - element.clientHeight
  element.style.height = `${element.scrollHeight + border}px`
}

// The server answers a refusal as JSON, but the stream is requested as text.
const errorMessage = (error: unknown): string => {
  const message =
    isAxiosError(error) && typeof error.response?.data === 'string'
      ? errorBodyMessage(error.response.data)
      : undefined
  return message ?? 'The suggestions could not be loaded. Please try again.'
}

export function ActionItemSuggestions({
  courseParticipationID,
  onAdd,
}: ActionItemSuggestionsProps) {
  const { phaseId } = useParams<{ phaseId: string }>()
  const coursePhaseID = phaseId ?? ''
  const { feedbackItems } = useGetFeedbackItemsForStudent(courseParticipationID)

  const [streamed, setStreamed] = useState('')
  const [drafts, setDrafts] = useState<SuggestionDraft[]>([])
  const [targets, setTargets] = useState<Record<string, string>>({})
  const [eventError, setEventError] = useState(false)

  const postEvent = useMutation({
    mutationFn: ({ callId, event }: SuggestionEventRequest) =>
      callId
        ? assessmentApi.actionItemSuggestions.postEvent(coursePhaseID, callId, event)
        : Promise.reject(new Error('The suggestion has no audit call to record the event on')),
    onError: () => setEventError(true),
  })

  const suggest = useMutation({
    mutationFn: () =>
      assessmentApi.actionItemSuggestions.stream(coursePhaseID, courseParticipationID, (raw) =>
        setStreamed(readChatStream(raw).content),
      ),
    onMutate: () => {
      setStreamed('')
      setDrafts([])
      setEventError(false)
    },
    onSuccess: (result) => {
      const content = readChatStream(result.raw).content
      setStreamed(content)
      setTargets(citationTargets(result.feedbackItemIds))
      setDrafts(
        parseSuggestions(content).map((suggestion, index) => ({
          ...suggestion,
          key: `${result.callId ?? 'call'}-${index}`,
          draft: suggestion.text,
          callId: result.callId,
        })),
      )
      if (result.callId) {
        assessmentApi.actionItemSuggestions
          .postEvent(coursePhaseID, result.callId, { type: 'shown' })
          .catch(() => setEventError(true))
      }
    },
  })

  const feedbackById = useMemo(
    () => new Map<string, FeedbackItem>(feedbackItems.map((item) => [item.id, item])),
    [feedbackItems],
  )

  const [addingKey, setAddingKey] = useState<string>()

  const updateDraft = (key: string, draft: string) =>
    setDrafts((previous) => previous.map((item) => (item.key === key ? { ...item, draft } : item)))

  const remove = (key: string) =>
    setDrafts((previous) => previous.filter((item) => item.key !== key))

  const add = async (suggestion: SuggestionDraft) => {
    const action = suggestion.draft.trim()
    if (!action) return
    setAddingKey(suggestion.key)
    try {
      await onAdd(action)
      const distance = editDistance(suggestion.text, action)
      postEvent.mutate({
        callId: suggestion.callId,
        event: distance === 0 ? { type: 'accepted' } : { type: 'edited', editDistance: distance },
      })
      remove(suggestion.key)
    } finally {
      setAddingKey(undefined)
    }
  }

  const dismiss = (suggestion: SuggestionDraft) => {
    postEvent.mutate({ callId: suggestion.callId, event: { type: 'rejected' } })
    remove(suggestion.key)
  }

  const finished = suggest.isSuccess

  return (
    <section
      aria-label='AI action item suggestions'
      className='space-y-3 rounded-md border border-dashed border-border p-4'
    >
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='flex items-center gap-2'>
          <Sparkles className='h-4 w-4 text-muted-foreground' />
          <h3 className='text-sm font-semibold text-foreground'>Suggestions</h3>
          <Badge variant='outline'>AI-generated</Badge>
        </div>
        <Button
          size='sm'
          variant='outline'
          onClick={() => suggest.mutate()}
          disabled={suggest.isPending}
        >
          {suggest.isPending ? (
            <Loader2 className='mr-2 h-4 w-4 animate-spin' />
          ) : (
            <Sparkles className='mr-2 h-4 w-4' />
          )}
          {finished || suggest.isError ? 'Suggest Again' : 'Suggest Action Items'}
        </Button>
      </div>
      <p className='text-xs text-muted-foreground'>
        Condensed from this student&apos;s self and peer feedback after the assessment was
        completed. Review each suggestion: nothing is added unless you add it.
      </p>

      {suggest.isPending && (
        <p className='whitespace-pre-wrap text-sm text-muted-foreground' aria-live='polite'>
          {streamed || 'Waiting for the model...'}
        </p>
      )}

      {suggest.isError && (
        <div className='flex items-center gap-2 rounded-md bg-destructive/10 p-2 text-xs text-destructive'>
          <AlertCircle className='h-3 w-3' />
          <p>{errorMessage(suggest.error)}</p>
        </div>
      )}

      {finished && drafts.length === 0 && (
        <p className='text-sm text-muted-foreground'>
          {streamed ? 'No suggestions left.' : 'The model returned no suggestions.'}
        </p>
      )}

      <TooltipProvider>
        <ul className='space-y-3'>
          {drafts.map((suggestion) => (
            <li key={suggestion.key} className='space-y-2'>
              <Textarea
                ref={growToContent}
                aria-label='Suggested action item'
                className='min-h-[60px] resize-none overflow-hidden'
                value={suggestion.draft}
                onChange={(event) => {
                  updateDraft(suggestion.key, event.target.value)
                  growToContent(event.target)
                }}
              />
              <div className='flex flex-wrap items-center justify-between gap-2'>
                <div className='flex flex-wrap gap-1'>
                  {suggestion.citations.map((label) => {
                    const item = feedbackById.get(targets[label] ?? '')
                    return (
                      <Tooltip key={label}>
                        <TooltipTrigger asChild>
                          <Badge variant='secondary' className='cursor-help' tabIndex={0}>
                            {label}
                          </Badge>
                        </TooltipTrigger>
                        <TooltipContent className='max-w-xs'>
                          {item
                            ? `${item.type} evaluation, ${item.feedbackType}: ${item.feedbackText}`
                            : 'A feedback item of this student'}
                        </TooltipContent>
                      </Tooltip>
                    )
                  })}
                </div>
                <div className='flex gap-2'>
                  <Button size='sm' variant='ghost' onClick={() => dismiss(suggestion)}>
                    <X className='mr-1 h-4 w-4' />
                    Dismiss
                  </Button>
                  <Button
                    size='sm'
                    onClick={() => add(suggestion)}
                    disabled={!suggestion.draft.trim() || addingKey !== undefined}
                  >
                    {addingKey === suggestion.key ? (
                      <Loader2 className='mr-1 h-4 w-4 animate-spin' />
                    ) : (
                      <Check className='mr-1 h-4 w-4' />
                    )}
                    Add as Action Item
                  </Button>
                </div>
              </div>
            </li>
          ))}
        </ul>
      </TooltipProvider>

      {eventError && (
        <p className='text-xs text-destructive' role='alert'>
          Your decision on a suggestion could not be recorded for the AI audit log.
        </p>
      )}
    </section>
  )
}
